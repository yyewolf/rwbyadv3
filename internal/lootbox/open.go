package lootbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Kind names a shelf row: "classic", "rare", "special" (no set, no
// card), "set:<set id>", or "card" (special boxes tied to a card). ""
// with Count > 1 is a bulk open.
type Kind string

const (
	// KindBulk is the empty kind: a bulk open takes classic then rare
	// boxes from the whole shelf, never special, set or card boxes.
	KindBulk Kind = ""

	// KindCard is special boxes granted for one card.
	KindCard Kind = "card"
)

// KindOf maps a box row onto the shelf row it opens from.
func KindOf(b *models.LootBox) Kind {
	if b.Type == models.LootBoxSpecial {
		if b.CardTypeID != nil {
			return KindCard
		}
		if b.SetID != nil {
			return Kind("set:" + *b.SetID)
		}
	}
	return Kind(b.Type)
}

// OpenRequest asks for one open run. Count is 1, a bulk count, or -1 for
// all; BackpackSize is deps.Config.App.BackpackSize.
type OpenRequest struct {
	// Rand rolls the cards; deps.Deps.Rand outside tests.
	Rand         lootkit.Source
	PlayerID     string
	Kind         Kind
	Count        int // 1, 10, or -1 for all
	BackpackSize int // deps.Config.App.BackpackSize
	Now          time.Time
}

// OpenResult is what an open run produced. Cards is in opening order,
// and Left counts the boxes of the bulk set that stayed unopened.
type OpenResult struct {
	Cards []*models.Card // in opening order
	Left  int            // boxes requested but not opened because the backpack is full
	// NewBadges lists the collection badges this open newly earned, empty
	// when none or when the badge check failed.
	NewBadges []badges.Badge
}

// errNoRand is a caller that forgot the random source: a wiring bug, not
// a player error.
var errNoRand = errors.New("lootbox: open without a random source")

var (
	ErrNoBox   = errors.New("no box of this kind")
	ErrNoSlots = errors.New("no available slots in the backpack")
)

// Open opens loot boxes in one transaction: it locks the player's row,
// counts the free backpack slots, claims the boxes by deleting them,
// rolls each and inserts the cards, and selects the first card for a
// player who has none. A double click, or two tabs on the same box,
// serializes on the player lock: the loser finds no box and gets
// ErrNoBox, so two opens never produce two cards.
func Open(ctx context.Context, db *models.DB, req OpenRequest) (*OpenResult, error) {
	if req.Rand == nil {
		return nil, errNoRand
	}
	var res *OpenResult

	err := db.Tx(ctx, func(tx *models.DB) error {
		var err error
		res, err = openTx(ctx, tx, req)
		return err
	})
	if err != nil {
		return nil, err
	}

	return res, nil
}

func openTx(ctx context.Context, tx *models.DB, req OpenRequest) (*OpenResult, error) {
	// Hold the player's row so slots cannot fill under this open.
	player, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, req.PlayerID)).
		IncludeOne(&models.Players.SelectedCard).
		ForUpdate().
		Single(ctx)
	if err != nil {
		return nil, err
	}

	count, err := tx.PlayerCards(player.ID).Count(ctx)
	if err != nil {
		return nil, err
	}

	free := player.FreeSlots(req.BackpackSize, count)
	if free <= 0 {
		return nil, ErrNoSlots
	}

	boxes, bulkTotal, err := selectBoxes(ctx, tx, player.ID, req, free)
	if err != nil {
		return nil, err
	}
	if len(boxes) == 0 {
		return nil, ErrNoBox
	}

	// Claim the boxes by deleting them; a box that vanished meanwhile
	// rolls the whole open back.
	ids := make([]uuid.UUID, 0, len(boxes))
	for _, box := range boxes {
		ids = append(ids, box.ID)
	}
	n, err := tx.LootBoxes.Where(ant.In(&models.LootBoxes.ID, ids...)).Delete(ctx)
	if err != nil {
		return nil, err
	}
	if n != int64(len(ids)) {
		return nil, ErrNoBox
	}

	opened := make([]*models.Card, 0, len(boxes))
	for i, box := range boxes {
		card := OpenBox(req.Rand, box, cards.Cards, req.Now)
		if card == nil {
			return nil, fmt.Errorf("lootbox: no card to roll for box %s", box.ID)
		}

		card.PlayerID = player.ID
		card.Position = float64(count + int64(i))

		if err := tx.Cards.Insert(ctx, card); err != nil {
			return nil, err
		}

		// The open is recorded in the same transaction: one box.opened for
		// the box and one card.created per card it made.
		if err := ledger.Record(ctx, tx,
			ledger.Event{
				Kind:     ledger.KindBoxOpened,
				Source:   ledger.SourceLootbox,
				PlayerID: player.ID,
				CardID:   &card.ID,
				Data: map[string]any{
					"box":      string(box.Type),
					"contents": []string{card.CardType},
				},
			},
			ledger.Event{
				Kind:     ledger.KindCardCreated,
				Source:   ledger.SourceLootbox,
				PlayerID: player.ID,
				CardID:   &card.ID,
				Data: map[string]any{
					"type":     card.CardType,
					"rarity":   card.Rarity,
					"iv":       card.IndividualValue,
					"box_type": string(box.Type),
				},
			},
		); err != nil {
			return nil, err
		}

		opened = append(opened, card)
	}

	// If the user does not have a selected card, the first one is it.
	if player.SelectedCard == nil {
		if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.SelectedCardID, &opened[0].ID)); err != nil {
			return nil, err
		}
	}

	res := &OpenResult{
		Cards: opened,
		Left:  bulkTotal - len(opened),
	}
	res.NewBadges = badges.Collect(ctx, tx, ledger.SourceLootbox, player.ID, cards.Cards, req.Now)

	return res, nil
}

// selectBoxes picks the boxes one open run takes: for Count 1 the oldest
// box of the kind, for a bulk open classic then rare boxes oldest first,
// limited to the free slots. bulkTotal is how many boxes the whole bulk
// set holds, so Left can report what stayed behind.
func selectBoxes(ctx context.Context, tx *models.DB, playerID string, req OpenRequest, free int64) (boxes []*models.LootBox, bulkTotal int, err error) {
	if req.Count == 1 && req.Kind != KindBulk {
		conds := append([]ant.Cond{ant.Eq(&models.LootBoxes.PlayerID, playerID)}, kindFilter(req.Kind)...)
		boxes, err = tx.LootBoxes.
			Where(conds...).
			OrderBy(&models.LootBoxes.CreatedAt).
			Limit(1).
			All(ctx)
		return boxes, 0, err
	}

	bulk, err := tx.LootBoxes.
		Where(
			ant.Eq(&models.LootBoxes.PlayerID, playerID),
			ant.In(&models.LootBoxes.Type, models.LootBoxClassic, models.LootBoxRare),
		).
		Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	limit := free
	if req.Count >= 0 {
		limit = min(int64(req.Count), free)
	}

	// Classic before rare: with only the two bulk tiers selected, the
	// type order is the tier order.
	boxes, err = tx.LootBoxes.
		Where(
			ant.Eq(&models.LootBoxes.PlayerID, playerID),
			ant.In(&models.LootBoxes.Type, models.LootBoxClassic, models.LootBoxRare),
		).
		OrderBy(&models.LootBoxes.Type).
		ThenBy(&models.LootBoxes.CreatedAt).
		Limit(int(limit)).
		All(ctx)
	return boxes, int(bulk), err
}

// kindFilter is the WHERE for one kind's boxes: a tier row holds plain
// boxes of that tier, a set row the special boxes carrying the set, and
// the card row the special boxes granted for a card.
func kindFilter(k Kind) []ant.Cond {
	if set, ok := strings.CutPrefix(string(k), "set:"); ok {
		return []ant.Cond{
			ant.Eq(&models.LootBoxes.Type, models.LootBoxSpecial),
			ant.Eq(&models.LootBoxes.SetID, &set),
		}
	}

	switch {
	case k == KindCard:
		return []ant.Cond{
			ant.Eq(&models.LootBoxes.Type, models.LootBoxSpecial),
			ant.IsNotNull(&models.LootBoxes.CardTypeID),
		}
	case k == Kind(models.LootBoxSpecial):
		// The special row is only plain special boxes: set and card
		// boxes have rows of their own.
		return []ant.Cond{
			ant.Eq(&models.LootBoxes.Type, models.LootBoxSpecial),
			ant.IsNull(&models.LootBoxes.CardTypeID),
			ant.IsNull(&models.LootBoxes.SetID),
		}
	default:
		return []ant.Cond{ant.Eq(&models.LootBoxes.Type, models.LootBoxType(k))}
	}
}
