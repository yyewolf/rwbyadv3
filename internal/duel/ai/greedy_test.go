package ai

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
)

// strikerCard has two attacks, one weak and one strong, and no semblance.
func strikerCard() *cards.Card {
	return &cards.Card{
		ID:        "striker",
		Name:      "Striker",
		BaseStats: cards.BaseStats{Health: 100, Aura: 100, Armor: 0, Damage: 100, Healing: 0, Speed: 0},
		Attacks: []cards.Attack{
			{ID: "weak", Name: "Weak", Power: 10, Speed: 0},
			{ID: "strong", Name: "Strong", Power: 50, Speed: 0},
		},
	}
}

// targetCard answers with one weak attack.
func targetCard() *cards.Card {
	return &cards.Card{
		ID:        "target",
		Name:      "Target",
		BaseStats: cards.BaseStats{Health: 100, Aura: 100, Armor: 0, Damage: 10, Healing: 0, Speed: 0},
		Attacks: []cards.Attack{
			{ID: "poke", Name: "Poke", Power: 1, Speed: 0},
		},
	}
}

// newTestFight builds a fight between a (side A) and b (side B).
func newTestFight(t *testing.T, a, b *cards.Card, seed uint64) *duel.Fight {
	t.Helper()

	fa := duel.NewFighter(a, cards.ComputeStats(a, 10, 50, 0, 0))
	fb := duel.NewFighter(b, cards.ComputeStats(b, 10, 50, 0, 0))
	f, err := duel.New(fa, fb, seed, duel.DefaultRules())
	if err != nil {
		t.Fatalf("build fight: %v", err)
	}
	return f
}

// TestGreedyChoosesLegal checks that Greedy only ever plays a choice the
// side's fight lists as legal.
func TestGreedyChoosesLegal(t *testing.T) {
	a, b := strikerCard(), targetCard()
	f := newTestFight(t, a, b, 1)

	cardOf := [2]*cards.Card{a, b}
	for _, s := range []duel.Side{duel.SideA, duel.SideB} {
		got := Greedy(f, s, cardOf[s])
		legal := false
		for _, c := range f.Choices(s) {
			if c == got {
				legal = true
				break
			}
		}
		if !legal {
			t.Errorf("side %d: Greedy chose %+v, which is not a legal choice", s, got)
		}
	}
}

// TestGreedyPrefersHigherPower checks that the greedy policy plays the
// higher-power attack when both are legal.
func TestGreedyPrefersHigherPower(t *testing.T) {
	a, b := strikerCard(), targetCard()
	f := newTestFight(t, a, b, 1)

	got := Greedy(f, duel.SideA, a)
	if got != (duel.Choice{Attack: "strong"}) {
		t.Errorf("Greedy chose %+v, want the strong attack", got)
	}
}

// TestGreedyNoChoices checks the defensive branch: with no legal choice the
// policy returns the zero choice instead of guessing.
func TestGreedyNoChoices(t *testing.T) {
	a, b := strikerCard(), targetCard()
	f := newTestFight(t, a, b, 1)

	// The engine guarantees a live fight a legal choice, so clearing the
	// card's attacks after the build is the only way to reach the branch.
	a.Attacks = nil
	if got := Greedy(f, duel.SideA, a); got != (duel.Choice{}) {
		t.Errorf("Greedy with no choices = %+v, want the zero choice", got)
	}
}

// TestGreedyDeterministic checks that the same fight state gives the same
// choice twice, turn after turn.
func TestGreedyDeterministic(t *testing.T) {
	a, b := strikerCard(), targetCard()
	f := newTestFight(t, a, b, 7)

	for turn := 1; ; turn++ {
		first := Greedy(f, duel.SideA, a)
		second := Greedy(f, duel.SideA, a)
		if first != second {
			t.Fatalf("turn %d: two calls gave %+v and %+v", turn, first, second)
		}

		events, err := f.Resolve(first, Greedy(f, duel.SideB, b))
		if err != nil {
			t.Fatalf("turn %d: resolve: %v", turn, err)
		}
		if len(events) == 0 {
			t.Fatalf("turn %d: resolve returned no events", turn)
		}
		if _, over := f.Result(); over {
			break
		}
		if turn >= 100 {
			t.Fatal("the fight did not end")
		}
	}
}
