package activity

import "testing"

import "github.com/yyewolf/rwbyadv3/internal/models"

// TestCardViewCarriesEV: the Activity's card view carries the trained EV
// next to the IV, so the collection can show it.
func TestCardViewCarriesEV(t *testing.T) {
	card := &models.Card{CardType: "ruby", IndividualValue: 71.23, EffortValue: 6}
	if got := cardView(card, 1, false).EV; got != 6 {
		t.Errorf("EV %d, want 6", got)
	}

	if got := cardView(&models.Card{CardType: "ruby", IndividualValue: 71.23}, 1, false).EV; got != 0 {
		t.Errorf("EV %d, want 0 for an untrained card", got)
	}
}
