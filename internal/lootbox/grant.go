package lootbox

import (
	"context"
	"errors"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrSetTooSmall reports a set grant for a set with fewer than two
// families: a one-character set box is a card box instead.
var ErrSetTooSmall = errors.New("a set box needs a set of at least 2 characters")

// Sets counts, per set name, how many families — a base card and its
// variants — carry at least one member with it. A set box needs at least
// two families: a one-character set box is a card box.
func Sets(cs map[string]*cards.Card) map[string]int {
	families := make(map[string]map[string]bool)
	for _, c := range cs {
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
// grant special boxes; no command grants them yet.
func GrantSpecial(ctx context.Context, tx *models.DB, playerID, cardTypeID, setID string, cs map[string]*cards.Card) error {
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

	return tx.LootBoxes.Insert(ctx, box)
}
