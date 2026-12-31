package admin

import (
	"slices"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestGrantOptions: cards read by name, a set needs two characters, and
// earned badges are not on offer.
func TestGrantOptions(t *testing.T) {
	previous := cards.Cards
	t.Cleanup(func() { cards.Cards = previous })
	cards.Cards = map[string]*cards.Card{
		"b": {ID: "b", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}},
		"c": {ID: "c", Name: "Ruby Rose", Categories: []string{"Team RWBY", "Solo"}},
	}

	o := GrantOptions()
	if len(o.Cards) != 2 || o.Cards[0].ID != "c" || o.Cards[1].ID != "b" {
		t.Errorf("cards = %v, want them by name", o.Cards)
	}
	if !slices.Equal(o.Sets, []string{"Team RWBY"}) {
		t.Errorf("sets = %v, want only Team RWBY", o.Sets)
	}

	ids := make([]string, 0, len(o.Badges))
	for _, b := range o.Badges {
		ids = append(ids, b.ID)
	}
	if !slices.Equal(ids, []string{"veteran", "developer"}) {
		t.Errorf("badges = %v, want the granted ones", ids)
	}
}
