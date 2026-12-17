// Package upgrade holds the pure rules of the card EV minigame: the entry
// fee, the push odds and the session steps, pinned in a rulebook golden.
package upgrade

import (
	"math"
	"math/rand"
	"time"
)

const (
	// EVCap is the highest EV a card can carry.
	EVCap = 15
	// FeeBase is the entry fee of a card at EV 0, in liens.
	FeeBase = 5000
	// FeeGrowth multiplies the entry fee for every EV the card already has.
	FeeGrowth = 1.2
	// P0 is the hit chance of the first push on a card at EV 0.
	P0 = 0.55
	// PushDecay multiplies the hit chance for every push already made in the session.
	PushDecay = 0.7
	// EVPenalty takes this share of the hit chance per EV the card carries.
	EVPenalty = 0.04
	// IdleTimeout is how long an open session can sit before it auto-banks.
	IdleTimeout = 10 * time.Minute
)

// Fee is the entry fee of a session on a card at EV ev, in liens. It depends
// on the card's current EV only, and is destroyed on start.
func Fee(ev int) int64 {
	return int64(math.Round(FeeBase * math.Pow(FeeGrowth, float64(ev))))
}

// HitChance is the chance that push number push (0-based) hits, on a card
// whose EV plus unbanked pile is ev.
func HitChance(ev, push int) float64 {
	return P0 * math.Pow(PushDecay, float64(push)) * (1 - EVPenalty*float64(ev))
}

// Step is what one push did to the session.
type Step int

const (
	// StepHit is a hit that did not reach the cap: the session continues.
	StepHit Step = 0
	// StepMiss lost the unbanked pile and ends the session.
	StepMiss Step = 1
	// StepCapped is a hit that reached EVCap, so the session banks.
	StepCapped Step = 2
)

// State is a session's position in the minigame: the card's EV when it
// started, the unbanked pile won so far, and how many pushes were made.
type State struct {
	StartEV  int
	Unbanked int
	Pushes   int
}

// Push rolls one push. A hit adds 1 to the unbanked pile (StepCapped when
// the card reaches EVCap); a miss drops the pile and ends the session.
func (s State) Push(rng *rand.Rand) (State, Step) {
	if rng.Float64() < HitChance(s.StartEV+s.Unbanked, s.Pushes) {
		next := State{StartEV: s.StartEV, Unbanked: s.Unbanked + 1, Pushes: s.Pushes + 1}
		if next.StartEV+next.Unbanked >= EVCap {
			return next, StepCapped
		}
		return next, StepHit
	}
	return State{StartEV: s.StartEV, Unbanked: 0, Pushes: s.Pushes + 1}, StepMiss
}

// AverageCostToMax simulates runs of full upgrades from EV 0 to EVCap and
// returns their mean cost in liens. Each session pays Fee(ev) up front, then
// pushes until it misses (the unbanked pile is lost), banks after bankAfter
// hits, or reaches the cap.
func AverageCostToMax(bankAfter, runs int, seed int64) float64 {
	rng := rand.New(rand.NewSource(seed))
	var total int64
	for range runs {
		ev := 0
		for ev < EVCap {
			total += Fee(ev)
			s := State{StartEV: ev}
			hits := 0
			for {
				var step Step
				s, step = s.Push(rng)
				if step == StepMiss {
					break
				}
				hits++
				if step == StepCapped || hits >= bankAfter {
					ev = min(EVCap, s.StartEV+s.Unbanked)
					break
				}
			}
		}
	}
	return float64(total) / float64(runs)
}
