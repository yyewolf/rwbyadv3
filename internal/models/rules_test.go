package models

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the progression rules the models carry: the XP curves,
// the XP rewards' bounds, rarities, a new player and the defaults.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("New player")
	p := NewPlayer("id", "name")
	b.Rule("liens", p.Liens)
	b.Rule("level", p.Level)
	b.Rule("backpack level", p.BackpackLevel)
	b.Rule("dungeons per reset", MaxDungeons)
	b.Rule("max slots", "backpack level × backpack size")
	for _, lvl := range []int64{1, 2, 5} {
		q := &Player{BackpackLevel: lvl, BackpackReservedSlots: 1, Cards: make([]Card, 3)}
		b.Rule(fmt.Sprintf("slots at backpack %d, size 25, 3 cards, 1 reserved", lvl), fmt.Sprintf("max %d free %d", q.MaxSlots(25), q.AvailableSlots(25)))
	}

	b.Section("Defaults")
	b.Rule("player settings", fmt.Sprintf("%+v", *DefaultPlayerSettings("p")))
	b.Rule("guild settings", fmt.Sprintf("%+v", *DefaultGuildSetting("g")))

	b.Section("Rarities")
	for r := 0; r <= 5; r++ {
		c := &Card{Rarity: r, Buffs: r % 3}
		b.Rule(fmt.Sprintf("rarity %d buffs %d", r, c.Buffs), fmt.Sprintf("%s color=%#06x", c.RarityString(), c.RarityToColor()))
	}

	b.Section("Effective value")
	b.Rule("effective value of IV 98 EV 15", fmt.Sprintf("%.2f%%", (&Card{IndividualValue: 98, EffortValue: 1500}).EffectiveIV()))

	b.Section("Box types")
	for _, bt := range LootBoxTypes() {
		b.Rule(string(bt), bt.Label())
	}

	levels := []int64{1, 2, 3, 5, 10, 15, 20, 30, 50, 75, 100, 150, 200, 300, 499, 500}

	b.Section("Card XP to next level")
	for _, lvl := range levels {
		b.Rule(fmt.Sprint("level ", lvl), (&Card{Level: lvl}).GetNextLevelXP())
	}
	b.Section("Player XP to next level")
	for _, lvl := range levels {
		b.Rule(fmt.Sprint("level ", lvl), (&Player{Level: lvl}).GetNextLevelXP())
	}

	// bounds rolls a reward at the bottom and the top of its range.
	bounds := func(f func(r lootkit.Source) int64) string {
		return fmt.Sprintf("%d..%d", f(lootkittest.At(0)), f(lootkittest.At(lootkittest.Top)))
	}

	b.Section("Card XP reward (min..max) by level: multiplier 1, 5; boosted")
	for _, lvl := range levels {
		c := &Card{Level: lvl}
		b.Linef("level %d: x1 %s, x5 %s, x5 boosted %s", lvl,
			bounds(func(r lootkit.Source) int64 { return c.GetXPReward(r, 1, false) }),
			bounds(func(r lootkit.Source) int64 { return c.GetXPReward(r, 5, false) }),
			bounds(func(r lootkit.Source) int64 { return c.GetXPReward(r, 5, true) }))
	}
	b.Section("Player XP reward (min..max) by level: difficulty 1, 3; boosted")
	for _, lvl := range levels {
		q := &Player{Level: lvl}
		b.Linef("level %d: d1 %s, d3 %s, d1 boosted %s", lvl,
			bounds(func(r lootkit.Source) int64 { return q.GetXPReward(r, 1, false) }),
			bounds(func(r lootkit.Source) int64 { return q.GetXPReward(r, 3, false) }),
			bounds(func(r lootkit.Source) int64 { return q.GetXPReward(r, 1, true) }))
	}

	b.Section("Giving XP")
	c := &Card{Level: 1, ExperiencePointsThreshold: (&Card{Level: 1}).GetNextLevelXP()}
	up := c.GiveXP(10_000)
	b.Rule("a level 1 card given 10000 XP", fmt.Sprintf("level %d, %d/%d, level up %v", c.Level, c.ExperiencePoints, c.ExperiencePointsThreshold, up))
	q := &Player{Level: 1, ExperiencePointsThreshold: (&Player{Level: 1}).GetNextLevelXP()}
	up = q.GiveXP(10_000)
	b.Rule("a level 1 player given 10000 XP", fmt.Sprintf("level %d, %d/%d, level up %v", q.Level, q.ExperiencePoints, q.ExperiencePointsThreshold, up))
	q = &Player{Level: 1, ExperiencePoints: 0, ExperiencePointsThreshold: 30}
	b.Rule("reaching exactly the threshold levels up", q.GiveXP(30))
	now := time.Now()
	later := now.Add(time.Hour)
	b.Rule("XP boost active until its end", (&Player{XPBoostUntil: &later}).XPBoostActive(now) && !(&Player{XPBoostUntil: &now}).XPBoostActive(now))

	rulebook.Check(t, "rules", b)
}
