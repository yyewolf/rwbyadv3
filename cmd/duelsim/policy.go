package main

import (
	"fmt"
	"math/rand/v2"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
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

// greedyPolicy plays the best expected value this turn. Ties go to the first
// choice.
func greedyPolicy(cardA, cardB *cards.Card) Policy {
	cardOf := [2]*cards.Card{cardA, cardB}
	return func(f *duel.Fight, s duel.Side, _ *rand.Rand) duel.Choice {
		choices := f.Choices(s)
		if len(choices) == 0 {
			return duel.Choice{}
		}
		card := cardOf[s]
		best := choices[0]
		bestScore := greedyScore(card, f, s, best)
		for _, c := range choices[1:] {
			if score := greedyScore(card, f, s, c); score > bestScore {
				best, bestScore = c, score
			}
		}
		return best
	}
}

// greedyScore is the policy's expected value for one choice: an attack's
// post-armor damage plus its heal, or the semblance's aura cost doubled.
func greedyScore(card *cards.Card, f *duel.Fight, s duel.Side, c duel.Choice) int {
	if c.Semblance {
		return card.Semblance.AuraCost * 2
	}
	atk := findAttack(card, c.Attack)
	my := f.Snapshot(s).Stats
	foe := f.Snapshot(1 - s).Stats
	return atk.Power*my.Damage/100*100/(100+foe.Armor) + atk.Heal*my.Healing/100
}

func findAttack(card *cards.Card, id string) cards.Attack {
	for _, atk := range card.Attacks {
		if atk.ID == id {
			return atk
		}
	}
	return cards.Attack{}
}
