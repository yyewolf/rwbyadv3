package buffs

import (
	"fmt"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestCost pins the price table: the next buff on a card at n buffs costs
// Costs[n], and a card at the cap (or a nonsensical count) has no price.
func TestCost(t *testing.T) {
	for _, tc := range []struct {
		buffs int
		price int64
		ok    bool
	}{
		{0, 3, true},
		{1, 6, true},
		{2, 10, true},
		{3, 0, false},
		{-1, 0, false},
	} {
		price, ok := Cost(tc.buffs)
		if price != tc.price || ok != tc.ok {
			t.Errorf("Cost(%d) = %d, %v; want %d, %v", tc.buffs, price, ok, tc.price, tc.ok)
		}
	}
}

// TestRulebook pins the buff rules: the cap and price table, the stat
// multipliers each buff applies, and one sample card's stats as buffs
// stack. The multipliers must stay in sync with cards.ComputeStats, which
// the sample card section reads the stats from.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Constants")
	b.Consts(t, ".")
	// Costs is a var, so Consts does not see it.
	b.Rule("costs", Costs)

	b.Section("Cost of the next buff")
	total := int64(0)
	for n := 0; n < MaxBuffs; n++ {
		b.Rule(fmt.Sprintf("from %d buffs", n), Costs[n])
		total += Costs[n]
	}
	b.Rule("total to max", total)
	b.Rule("cost at the cap", "none")
	if total != 19 {
		t.Errorf("total to max = %d, want 19", total)
	}

	b.Section("Stat multipliers per buff")
	b.Linef("buffs health damage aura healing armor")
	for buffs := 0; buffs <= MaxBuffs; buffs++ {
		b.Linef("%d %.2f %.2f %.2f %.2f %.2f",
			buffs,
			math.Pow(3, float64(buffs)/7.0),
			math.Pow(3, float64(buffs)/7.0),
			math.Pow(3, float64(buffs)/9.0),
			math.Pow(3, float64(buffs)/10.0),
			math.Pow(3, float64(buffs)/14.0),
		)
	}

	b.Section("Sample card: level 50, IV 80, rarity 2")
	sample := &cards.Card{
		ID:   "ruby",
		Name: "Ruby Rose",
		BaseStats: cards.BaseStats{
			Health: 180, Aura: 80, Armor: 20, Damage: 50, Healing: 10, Speed: 5,
		},
	}
	b.Linef("buffs health aura armor damage healing speed")
	for buffs := 0; buffs <= MaxBuffs; buffs++ {
		s := cards.ComputeStats(sample, 50, 80, 2, buffs)
		b.Linef("%d %d %d %d %d %d %d",
			buffs, s.Health, s.Aura, s.Armor, s.Damage, s.Healing, s.Speed)
	}

	rulebook.Check(t, "rules", b)
}
