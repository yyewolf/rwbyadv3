package admin

import (
	"context"
	"fmt"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Boxes is a number of boxes of one kind. CardID or SetID, never both, ties
// special boxes to what they yield; other boxes take neither.
type Boxes struct {
	Type   models.LootBoxType
	Amount int64
	CardID string
	SetID  string
}

func (b Boxes) check() error {
	if err := checkAmount(b.Amount, MaxBoxes); err != nil {
		return err
	}

	switch b.Type {
	case models.LootBoxClassic, models.LootBoxRare:
		if b.CardID != "" || b.SetID != "" {
			return Refused("Only special boxes can be tied to a card or a set.")
		}
	case models.LootBoxSpecial:
		if b.CardID != "" && b.SetID != "" {
			return Refused("Pick a card or a set, not both.")
		}
	default:
		return Refused("Unknown box type.")
	}
	return nil
}

// data is what the action's ledger row says about the boxes.
func (b Boxes) data() map[string]any {
	data := map[string]any{"box": string(b.Type), "amount": b.Amount}
	if b.CardID != "" {
		data["card"] = b.CardID
	}
	if b.SetID != "" {
		data["set"] = b.SetID
	}
	return data
}

func (b Boxes) String() string {
	if b.Amount == 1 {
		return fmt.Sprintf("1 %s box", b.Type)
	}
	return fmt.Sprintf("%d %s boxes", b.Amount, b.Type)
}

// checkGift also checks that the boxes can be opened: their card or set must
// exist. Boxes to take back may name one that is gone.
func (b Boxes) checkGift() error {
	if err := b.check(); err != nil {
		return err
	}
	if _, ok := cards.Cards[b.CardID]; b.CardID != "" && !ok {
		return Refused("Unknown card.")
	}
	if b.SetID != "" && lootbox.Sets(cards.Cards)[b.SetID] < 2 {
		return Refused("A set box needs a set of at least 2 characters.")
	}
	return nil
}

// give puts the boxes on a player's shelf, each with its box.given.
func (b Boxes) give(ctx context.Context, tx *models.DB, playerID string, opts ...ledger.Opt) error {
	if b.Type == models.LootBoxSpecial {
		for range b.Amount {
			// GrantSpecial records the box.given itself.
			if err := lootbox.GrantSpecial(ctx, tx, ledger.SourceAdmin, playerID, b.CardID, b.SetID, cards.Cards, opts...); err != nil {
				return err
			}
		}
		return nil
	}

	boxes := make([]*models.LootBox, b.Amount)
	given := make([]ledger.Event, b.Amount)
	for i := range boxes {
		boxes[i] = &models.LootBox{PlayerID: playerID, Type: b.Type}
		given[i] = ledger.Event{
			Kind:     ledger.KindBoxGiven,
			Source:   ledger.SourceAdmin,
			PlayerID: playerID,
			Data:     map[string]any{"box": string(b.Type)},
		}
		for _, opt := range opts {
			opt(&given[i])
		}
	}
	if err := tx.LootBoxes.Insert(ctx, boxes...); err != nil {
		return err
	}
	return ledger.Record(ctx, tx, given...)
}

// GiveBoxes adds boxes to a player's shelf and says what it did.
func (s *Service) GiveBoxes(ctx context.Context, a Action, gift Boxes) (string, error) {
	if err := gift.checkGift(); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		// The action is recorded once: the boxes have their own box.given.
		if err := a.record(ctx, tx, ledger.KindAdminGiveBox, gift.data()); err != nil {
			return err
		}
		return gift.give(ctx, tx, player.ID)
	})
	if err != nil {
		return "", err
	}

	a.log("give_box", "boxes", gift.data())
	return fmt.Sprintf("Gave %s to %s.", gift, player.Username) +
		s.tell(a, player, gift.gift(), gift.howToOpen()), nil
}

// TakeBoxes removes unopened boxes of exactly one kind, newest first, so a
// slipped grant goes before the boxes the player earned. It takes all it is
// asked for or nothing.
func (s *Service) TakeBoxes(ctx context.Context, a Action, taken Boxes) (string, error) {
	if err := taken.check(); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		card, set := ant.IsNull(&models.LootBoxes.CardTypeID), ant.IsNull(&models.LootBoxes.SetID)
		if taken.CardID != "" {
			card = ant.Eq(&models.LootBoxes.CardTypeID, &taken.CardID)
		}
		if taken.SetID != "" {
			set = ant.Eq(&models.LootBoxes.SetID, &taken.SetID)
		}
		boxes, err := tx.LootBoxes.
			Where(
				ant.Eq(&models.LootBoxes.PlayerID, player.ID),
				ant.Eq(&models.LootBoxes.Type, taken.Type),
				card, set,
			).
			OrderByDesc(&models.LootBoxes.CreatedAt).
			Limit(int(taken.Amount)).
			All(ctx)
		if err != nil {
			return err
		}
		if int64(len(boxes)) < taken.Amount {
			return Refused(fmt.Sprintf("%s only has %d of these boxes left.", player.Username, len(boxes)))
		}

		ids := make([]uuid.UUID, len(boxes))
		for i, box := range boxes {
			ids[i] = box.ID
		}
		if _, err := tx.LootBoxes.Where(ant.In(&models.LootBoxes.ID, ids...)).Delete(ctx); err != nil {
			return err
		}

		data := taken.data()
		data["what"] = "take_boxes"
		return a.record(ctx, tx, ledger.KindAdminOther, data)
	})
	if err != nil {
		return "", err
	}

	a.log("take_boxes", "boxes", taken.data())
	return fmt.Sprintf("Took %s from %s.", taken, player.Username), nil
}

// Shelf counts a player's unopened boxes by kind.
func (s *Service) Shelf(ctx context.Context, playerID string) ([]Boxes, error) {
	boxes, err := s.deps.DB.LootBoxes.
		Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).
		OrderBy(&models.LootBoxes.Type).
		ThenBy(&models.LootBoxes.CreatedAt).
		All(ctx)
	if err != nil {
		return nil, err
	}

	shelf := []Boxes{}
	at := map[Boxes]int{}
	for _, box := range boxes {
		kind := Boxes{Type: box.Type}
		if box.CardTypeID != nil {
			kind.CardID = *box.CardTypeID
		}
		if box.SetID != nil {
			kind.SetID = *box.SetID
		}
		i, ok := at[kind]
		if !ok {
			i = len(shelf)
			at[kind] = i
			shelf = append(shelf, kind)
		}
		shelf[i].Amount++
	}
	return shelf, nil
}
