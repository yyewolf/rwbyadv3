package duels

import (
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TurnLog is a duel replayed from its row: the fight in its stored state and
// the events each resolved turn emitted, oldest first.
type TurnLog struct {
	Turns [][]duel.Event
	Fight *duel.Fight
}

// ReplayFighters rebuilds a fight from fighter snapshots, a seed and the
// resolved choices, keeping every turn's events. It is Replay without the
// duel row, so a source that is not a duel can replay too.
func ReplayFighters(lib *duel.Library, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices) (*TurnLog, error) {
	f, turns, err := replayFight(lib, fighters, seed, choices, true)
	if err != nil {
		return nil, err
	}
	return &TurnLog{Turns: turns, Fight: f}, nil
}

// Replay rebuilds a duel's fight from its row like BuildFight, keeping every
// turn's events.
func Replay(lib *duel.Library, d *models.Duel) (*TurnLog, error) {
	return ReplayFighters(lib, d.Fighters.V, d.Seed, d.Choices.V)
}

// Recap sums up a finished duel for its end screen.
type Recap struct {
	ClashesWon [2]int
	Damage     [2]int
	BiggestHit struct {
		Side   int
		Attack string
		Amount int
	}
	Turns int
}

// RecapOf counts clashes won and damage dealt per side, and the single
// biggest hit (the earliest wins a tie). Only damage with an attacker counts:
// burn and bleed ticks are nobody's hit.
func RecapOf(log *TurnLog) Recap {
	r := Recap{Turns: len(log.Turns)}
	for _, events := range log.Turns {
		for _, ev := range events {
			switch ev.Kind {
			case duel.EventClash:
				r.ClashesWon[ev.Actor]++
			case duel.EventDamage:
				if ev.Source != "attack" && ev.Source != "semblance" && ev.Source != "script" {
					continue
				}
				r.Damage[ev.Actor] += ev.Amount
				if ev.Amount > r.BiggestHit.Amount {
					r.BiggestHit.Side = int(ev.Actor)
					r.BiggestHit.Attack = ev.Attack
					r.BiggestHit.Amount = ev.Amount
				}
			}
		}
	}
	return r
}
