// Package upgrade holds the pure rules of the card EV minigame: the entry
// fee, the push odds, the random gain of a hit and the session steps,
// pinned in a rulebook golden. EV is carried as integer hundredths
// ("centi-EV") everywhere, so caps and price checks are exact.
package upgrade

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/yyewolf/lootkit"
)

const (
	// EVCap is the highest EV a card can carry, in centi-EV: 1500 is +15.00.
	EVCap = 1500
	// FeeBase is the entry fee of a card at EV 0, in liens.
	FeeBase = 5000
	// FeeGrowth multiplies the entry fee for every full EV the card already has.
	FeeGrowth = 1.12
	// P0 is the hit chance of the first push on a card at EV 0.
	P0 = 0.55
	// PushDecay multiplies the hit chance for every push already made in the session.
	PushDecay = 0.7
	// EVPenalty takes this share of the hit chance per EV the card carries.
	EVPenalty = 0.04
	// GainMin is the smallest EV factor a hit can roll.
	GainMin = 0.50
	// GainMax is the largest EV factor a hit can roll.
	GainMax = 2.00
	// GainFalloff is the EV at which a hit's factor would fall to zero, so a
	// card at 20 EV would gain nothing: the cap keeps it above GainFloor.
	GainFalloff = 20.0
	// GainFloor is the smallest gain factor a hit keeps on a strong card.
	GainFloor = 0.20
	// BigGain is the roll factor from which a hit counts as a big one: the
	// top quarter of the GainMin..GainMax range.
	BigGain = 1.625
	// IdleTimeout is how long an open session can sit before it auto-banks.
	IdleTimeout = 10 * time.Minute
)

// Fee is the entry fee of a session on a card at centi-EV centi, in liens,
// rounded to ten. It depends on the card's current EV only, and is
// destroyed on start.
func Fee(centi int) int64 {
	return int64(math.Round(FeeBase*math.Pow(FeeGrowth, float64(centi)/100)/10)) * 10
}

// HitChance is the chance that push number push (0-based) hits, on a card
// whose EV plus unbanked pile is centi centi-EV.
func HitChance(centi, push int) float64 {
	return P0 * math.Pow(PushDecay, float64(push)) * (1 - EVPenalty*float64(centi)/100)
}

// gainFactor is the uniform factor a hit's gain starts from.
var gainFactor = lootkit.UniformFloat(GainMin, GainMax)

// Gain rolls the centi-EV a hit adds to the pile of a card at centi
// centi-EV: a uniform(0.50, 2.00) factor shrunk by the card's EV, rounded
// to one centi, never below 1 and clipped so the card stays at the cap.
// Big reports whether the roll landed in the top quarter of its range.
func Gain(r lootkit.Source, centi int) (gain int, big bool) {
	factor := gainFactor.Float(r)
	fall := math.Max(GainFloor, 1-float64(centi)/100/GainFalloff)
	gain = int(math.Round(100 * factor * fall))
	if gain < 1 {
		gain = 1
	}
	if room := EVCap - centi; gain > room {
		gain = room
	}
	return gain, factor >= BigGain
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
// All EV values are centi.
type State struct {
	StartEV  int
	Unbanked int
	Pushes   int
}

// Roll is what one winning push rolled: the centi-EV it added and whether
// the factor was a big one.
type Roll struct {
	Gained int
	Big    bool
}

// Push rolls one push. A hit adds a random gain to the unbanked pile
// (StepCapped when the card reaches EVCap); a miss drops the pile and ends
// the session.
func (s State) Push(r lootkit.Source) (State, Step, Roll) {
	hit := lootkit.Chance(HitChance(s.StartEV+s.Unbanked, s.Pushes), lootkit.Item(true))
	if len(lootkit.Roll(r, hit)) > 0 {
		gain, big := Gain(r, s.StartEV+s.Unbanked)
		next := State{StartEV: s.StartEV, Unbanked: s.Unbanked + gain, Pushes: s.Pushes + 1}
		if next.StartEV+next.Unbanked >= EVCap {
			return next, StepCapped, Roll{Gained: gain, Big: big}
		}
		return next, StepHit, Roll{Gained: gain, Big: big}
	}
	return State{StartEV: s.StartEV, Unbanked: 0, Pushes: s.Pushes + 1}, StepMiss, Roll{}
}

// AverageCostToMax simulates runs of full upgrades from EV 0 to EVCap and
// returns their mean cost in liens. Each session pays Fee(ev) up front, then
// pushes until it misses (the unbanked pile is lost), banks after bankAfter
// hits, or reaches the cap.
func AverageCostToMax(bankAfter, runs int, seed int64) float64 {
	rng := rand.NewPCG(uint64(seed), uint64(seed))
	var total int64
	for range runs {
		ev := 0
		for ev < EVCap {
			total += Fee(ev)
			s := State{StartEV: ev}
			hits := 0
			for {
				var step Step
				s, step, _ = s.Push(rng)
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
