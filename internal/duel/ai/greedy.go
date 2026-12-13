// Package ai holds the computer-controlled move policies shared by duelsim
// and the game's computer-played sides.
package ai

import (
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
)

// Greedy plays the best expected value this turn. Ties go to the first
// choice, and the same fight state always gives the same choice. It returns
// the zero choice when the side has no legal choice.
func Greedy(f *duel.Fight, s duel.Side, card *cards.Card) duel.Choice {
	choices := f.Choices(s)
	if len(choices) == 0 {
		return duel.Choice{}
	}
	best := choices[0]
	bestScore := greedyScore(card, f, s, best)
	for _, c := range choices[1:] {
		if score := greedyScore(card, f, s, c); score > bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

// greedyScore is Greedy's expected value for one choice: an attack's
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
