package releases

import (
	"slices"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestHeldTeams: the ballot's choices come from the real library, without a
// team that is out or only partly held back.
func TestHeldTeams(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	held := Held(cs)
	t.Log(held)
	for _, team := range []string{"Team RWBY", "White Fang", "Zwei", "/"} {
		if slices.Contains(held, team) {
			t.Errorf("%s is offered", team)
		}
	}
	for _, team := range held {
		if len(Members(cs, team)) < 2 {
			t.Errorf("%s has fewer than 2 characters", team)
		}
	}
}
