package missions

import (
	"github.com/yyewolf/lootkit"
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

// expeditionLoot names what an expedition can pay besides card XP.
type expeditionLoot string

const (
	liensLoot   expeditionLoot = "liens"
	classicLoot expeditionLoot = "classic box"
	rareLoot    expeditionLoot = "rare box"
	failedLoot  expeditionLoot = "failed"
)

// expeditionTable is what an expedition of kind with a card of cardLevel
// rolls. A mission pays Liens and maybe a classic box. A hunt first rolls
// whether it fails, which pays nothing but half the XP; otherwise it pays
// three times the Liens and its own box chances.
func expeditionTable(kind models.ExpeditionKind, cardLevel int64) lootkit.Entry[expeditionLoot] {
	liens := lootkit.Add(lootkit.Uniform(liensMin, liensMax), int(liensPerLevel*min(cardLevel, liensLevelCap)))
	if kind != models.ExpeditionHunt {
		return lootkit.All(
			lootkit.Amount(liensLoot, liens),
			lootkit.Chance(lootkit.Percent(missionClassicBoxChance), lootkit.Item(classicLoot)),
		)
	}
	return lootkit.OneOf(
		lootkit.Weight(huntFailureChance, lootkit.Item(failedLoot)),
		lootkit.Weight(100-huntFailureChance, lootkit.All(
			lootkit.Amount(liensLoot, lootkit.Scale(liens, huntRewardMultiplier)),
			lootkit.Chance(lootkit.Percent(huntClassicBoxChance), lootkit.Item(classicLoot)),
			lootkit.Chance(lootkit.Percent(huntRareBoxChance), lootkit.Item(rareLoot)),
		)),
	)
}

// rollRewards decides what an expedition pays. cardXP is the XP a mission
// would pay, as card.GetXPReward(missionCardXPMultiplier, boost) rolls it;
// a hunt pays that times three. boxesLeft is the room left in the player's
// backpack: rolled boxes beyond it are dropped.
func rollRewards(rng lootkit.Source, kind models.ExpeditionKind, cardXP int64, cardLevel int64, boxesLeft int64) Rewards {
	multiplier := int64(1)
	if kind == models.ExpeditionHunt {
		multiplier = huntRewardMultiplier
	}

	drops := lootkit.Roll(rng, expeditionTable(kind, cardLevel))
	if lootkit.Count(drops, failedLoot) > 0 {
		return Rewards{
			CardXP: cardXP * multiplier / 2,
			Failed: true,
		}
	}

	r := Rewards{
		CardXP:       cardXP * multiplier,
		Liens:        int64(lootkit.Count(drops, liensLoot)),
		ClassicBoxes: lootkit.Count(drops, classicLoot),
		RareBoxes:    lootkit.Count(drops, rareLoot),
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
