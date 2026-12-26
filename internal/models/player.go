package models

import (
	"math"
	"time"

	"github.com/yyewolf/lootkit"
)

// xpRoll draws the random part of an XP reward: uniform in [0, n).
func xpRoll(r lootkit.Source, n int) int { return lootkit.Uniform(0, n-1).Int(r) }

func (p *Player) GetDungeonState() *PlayerDungeonState {
	var t time.Time

	if !p.Limits.DungeonsResetAt.IsZero() {
		t = p.Limits.DungeonsResetAt
	}

	return &PlayerDungeonState{
		Left:  p.Limits.DungeonsLeft,
		Reset: t,

		Max: MaxDungeons,
	}
}

func (p *Player) LootBoxesCount() map[LootBoxType]int {
	var counts = make(map[LootBoxType]int)
	for _, b := range p.Lootboxes {
		counts[b.Type]++
	}
	return counts
}

func (p *Player) GetNextLevelXP() int64 {
	return int64(10*int(math.Pow(float64(p.Level), 1.8)) + 20)
}

// GetXPReward rolls the player XP of one reward at the given difficulty. A
// boost scales the roll by XPBoostPercent, like card XP.
func (p *Player) GetXPReward(r lootkit.Source, difficulty float64, boost bool) int64 {
	rint := int(5*difficulty*math.Pow(float64(p.Level), 1.48)) + 10
	add := int64(difficulty*float64(xpRoll(r, rint)) + 5 + math.Pow(float64(p.Level), 1.45))
	if boost {
		add = add * XPBoostPercent / 100
	}
	return add
}

// XPBoostActive reports whether a bought XP boost is running at now.
func (p *Player) XPBoostActive(now time.Time) bool {
	return p.XPBoostUntil != nil && now.Before(*p.XPBoostUntil)
}

func (p *Player) GiveXP(XP int64) (levelUp bool) {
	for p.ExperiencePoints+XP > p.ExperiencePointsThreshold {
		levelUp = true
		//if level up
		XP -= p.ExperiencePointsThreshold - p.ExperiencePoints
		p.Level++
		p.ExperiencePoints = 0
		p.ExperiencePointsThreshold = p.GetNextLevelXP()
	}
	p.ExperiencePoints += XP
	p.ExperiencePointsThreshold = p.GetNextLevelXP()
	return levelUp
}

// AvailableBalance is what the player can spend. Bidding moves liens out of
// the wallet and into LiensInAuction, so the wallet already excludes the
// liens a bid holds.
func (p *Player) AvailableBalance() int64 {
	return p.Liens
}

func (p *Player) MaxSlots(backpackSize int) int64 {
	return p.BackpackLevel * int64(backpackSize)
}

func (p *Player) AvailableSlots(backpackSize int) int64 {
	return p.FreeSlots(backpackSize, int64(len(p.Cards)))
}

// FreeSlots is how many more cards fit in the backpack of a player holding
// cards of them, counted by the caller: the slots their bids hold are taken.
// It is negative for a player over their limit.
func (p *Player) FreeSlots(backpackSize int, cards int64) int64 {
	return p.MaxSlots(backpackSize) - cards - p.BackpackReservedSlots
}
