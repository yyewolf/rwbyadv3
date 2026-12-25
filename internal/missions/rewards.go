package missions

import (
	"math/rand"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The reward parameters: a mission pays card XP at multiplier 2 and liens
// between two bounds plus a bonus per card level up to liensLevelCap, with a
// chance of a classic box. A hunt pays three times as much, with better boxes and a chance to
// fail and come back with half the XP and no liens.
const (
	missionCardXPMultiplier = 2
	huntRewardMultiplier    = 3

	liensMin      = 80
	liensMax      = 200
	liensPerLevel = 10
	// liensLevelCap is the highest card level the liens bonus counts. Past
	// it the bonus stays flat: uncapped, a level 500 card earned about
	// 200,000 liens a day on back to back expeditions.
	liensLevelCap = 100

	missionClassicBoxChance = 10 // percent
	huntClassicBoxChance    = 25 // percent
	huntRareBoxChance       = 5  // percent
	huntFailureChance       = 10 // percent
)

// Rewards is what an expedition hands out when it ends.
type Rewards struct {
	CardXP       int64
	Liens        int64
	ClassicBoxes int
	RareBoxes    int

	// Failed is a hunt that came back with half the XP and nothing else.
	Failed bool
	// BoxesDropped says at least one rolled box did not fit the backpack.
	BoxesDropped bool
}

// rollRewards decides what an expedition pays. cardXP is the XP a mission
// would pay, as card.GetXPReward(missionCardXPMultiplier, boost) rolls it;
// a hunt pays that times three. boxesLeft is the room left in the player's
// backpack: rolled boxes beyond it are dropped.
func rollRewards(rng *rand.Rand, kind models.ExpeditionKind, cardXP int64, cardLevel int64, boxesLeft int64) Rewards {
	multiplier := int64(1)
	classicChance := missionClassicBoxChance
	rareChance := 0

	if kind == models.ExpeditionHunt {
		multiplier = huntRewardMultiplier
		classicChance = huntClassicBoxChance
		rareChance = huntRareBoxChance

		if percent(rng) < huntFailureChance {
			return Rewards{
				CardXP: cardXP * multiplier / 2,
				Failed: true,
			}
		}
	}

	r := Rewards{
		CardXP: cardXP * multiplier,
		Liens:  multiplier * (rng.Int63n(liensMax-liensMin+1) + liensMin + liensPerLevel*min(cardLevel, liensLevelCap)),
	}

	if percent(rng) < classicChance {
		r.ClassicBoxes++
	}
	if percent(rng) < rareChance {
		r.RareBoxes++
	}

	// Fill the backpack with the boxes that fit; the rest are skipped.
	left := boxesLeft
	if int64(r.ClassicBoxes) > left {
		r.BoxesDropped = true
		r.ClassicBoxes = int(left)
		left = 0
	} else {
		left -= int64(r.ClassicBoxes)
	}
	if int64(r.RareBoxes) > left {
		r.BoxesDropped = true
		r.RareBoxes = int(left)
	}

	return r
}

// percent rolls a 0..99 die.
func percent(rng *rand.Rand) int {
	return rng.Intn(100)
}
