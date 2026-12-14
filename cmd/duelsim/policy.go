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
func newPolicy(name string, cardA, cardB *cards.Card, rules duel.Rules) (Policy, error) {
	switch name {
	case "random":
		return randomPolicy, nil
	case "greedy":
		return greedyPolicy(cardA, cardB), nil
	case "clash":
		return clashPolicy(cardA, cardB, rules.Clash), nil
	case "mixed":
		clash, greedy := clashPolicy(cardA, cardB, rules.Clash), greedyPolicy(cardA, cardB)
		return func(f *duel.Fight, s duel.Side, rng *rand.Rand) duel.Choice {
			if rng.IntN(2) == 0 {
				return clash(f, s, rng)
			}
			return greedy(f, s, rng)
		}, nil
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

// clashPolicy predicts the opponent's next clash type as the most frequent
// type among their last two choices (a tie goes to the latest) and plays the
// most powerful legal attack that beats it. With no prediction, or no such
// attack, it plays greedy.
func clashPolicy(cardA, cardB *cards.Card, rules duel.ClashRules) Policy {
	cardOf := [2]*cards.Card{cardA, cardB}
	return func(f *duel.Fight, s duel.Side, _ *rand.Rand) duel.Choice {
		if predicted, ok := predictClash(f.History(1-s), cardOf[1-s]); ok {
			best, bestPower := duel.Choice{}, -1
			for _, c := range f.Choices(s) {
				if c.Semblance {
					continue
				}
				atk := attackOf(cardOf[s], c.Attack)
				if atk == nil || rules.Winner(duel.ClashType(atk), predicted) != 0 {
					continue
				}
				if atk.Power > bestPower {
					best, bestPower = c, atk.Power
				}
			}
			if bestPower >= 0 {
				return best
			}
		}
		return ai.Greedy(f, s, cardOf[s])
	}
}

// predictClash is the most frequent clash type among the last two choices of
// a card's history, the latest winning a tie. A semblance counts as none.
func predictClash(history []duel.Choice, card *cards.Card) (string, bool) {
	if len(history) == 0 {
		return "", false
	}
	history = history[max(0, len(history)-2):]
	types := make([]string, len(history))
	for i, c := range history {
		types[i] = cards.ClashNone
		if atk := attackOf(card, c.Attack); atk != nil && !c.Semblance {
			types[i] = duel.ClashType(atk)
		}
	}
	latest := types[len(types)-1]
	best, bestCount := latest, 0
	for _, t := range types {
		n := 0
		for _, u := range types {
			if u == t {
				n++
			}
		}
		if n > bestCount || (n == bestCount && t == latest) {
			best, bestCount = t, n
		}
	}
	return best, true
}

// attackOf finds a card's attack by id, nil when it has none.
func attackOf(card *cards.Card, id string) *cards.Attack {
	for i := range card.Attacks {
		if card.Attacks[i].ID == id {
			return &card.Attacks[i]
		}
	}
	return nil
}
