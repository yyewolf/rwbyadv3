package main

import (
	"fmt"
	"math/rand/v2"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duel/ai"
)

// Policy picks a legal choice for one side of a fight. rng is the policies'
// own generator, separate from the fight's.
type Policy func(f *duel.Fight, s duel.Side, rng *rand.Rand) duel.Choice

// newPolicy builds the named policy. Greedy needs both fighters' cards to
// score their attacks and semblances: the fight does not expose them, so the
// policy keeps them in its closure.
func newPolicy(name string, cardA, cardB *cards.Card) (Policy, error) {
	switch name {
	case "random":
		return randomPolicy, nil
	case "greedy":
		return greedyPolicy(cardA, cardB), nil
	default:
		return nil, fmt.Errorf("unknown policy %q", name)
	}
}

// randomPolicy picks a uniformly random legal choice.
func randomPolicy(f *duel.Fight, s duel.Side, rng *rand.Rand) duel.Choice {
	choices := f.Choices(s)
	if len(choices) == 0 {
		return duel.Choice{}
	}
	return choices[rng.IntN(len(choices))]
}

// greedyPolicy plays the best expected value this turn, through the shared
// AI in internal/duel/ai. It keeps both fighters' cards because Greedy needs
// the acting side's card, which the fight does not expose.
func greedyPolicy(cardA, cardB *cards.Card) Policy {
	cardOf := [2]*cards.Card{cardA, cardB}
	return func(f *duel.Fight, s duel.Side, _ *rand.Rand) duel.Choice {
		return ai.Greedy(f, s, cardOf[s])
	}
}
