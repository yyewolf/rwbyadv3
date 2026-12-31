package lootbox

import (
	"context"
	"errors"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrSetTooSmall reports a set grant for a set with fewer than two
// families: a one-character set box is a card box instead.
var ErrSetTooSmall = errors.New("a set box needs a set of at least 2 characters")

// Sets counts, per set name, how many families — a base card and its
// variants — carry at least one lootable member with it. A set box needs
// at least two families: a one-character set box is a card box.
func Sets(cs map[string]*cards.Card) map[string]int {
	families := make(map[string]map[string]bool)
	for _, c := range cs {
		if !c.IsLootable() {
			continue
		}
		base := c.Base().ID
		if families[base] == nil {
			families[base] = make(map[string]bool)
		}
		for _, s := range c.Categories {
			families[base][s] = true
		}
	}

	out := make(map[string]int)
	for _, sets := range families {
		for s := range sets {
			out[s]++
		}
	}
	return out
}

// GrantSpecial gives a player one special box: for a card (cardTypeID set),
// for a set (setID set, refused with ErrSetTooSmall when the set has fewer
// than two families), or for any card (both empty). Only admins and events
// grant special boxes; no command grants them yet. The grant is recorded as
// one box.given in the same transaction, with the source naming who gave it.
func GrantSpecial(ctx context.Context, tx *models.DB, src ledger.Source, playerID, cardTypeID, setID string, cs map[string]*cards.Card, opts ...ledger.Opt) error {
	if setID != "" && Sets(cs)[setID] < 2 {
		return ErrSetTooSmall
	}

	box := &models.LootBox{
		PlayerID: playerID,
		Type:     models.LootBoxSpecial,
	}
	if cardTypeID != "" {
		box.CardTypeID = &cardTypeID
	}
	if setID != "" {
		box.SetID = &setID
	}

	if err := tx.LootBoxes.Insert(ctx, box); err != nil {
		return err
	}

	data := map[string]any{"box": string(box.Type)}
	if cardTypeID != "" {
		data["card"] = cardTypeID
	}
	if setID != "" {
		data["set"] = setID
	}
	ev := ledger.Event{
		Kind:     ledger.KindBoxGiven,
		Source:   src,
		PlayerID: playerID,
		Data:     data,
	}
	for _, opt := range opts {
		opt(&ev)
	}
	return ledger.Record(ctx, tx, ev)
}
