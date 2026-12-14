package lootbox

import (
	"fmt"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// TestRulebook pins the box odds over the real card library: the rarity
// and IV distribution per tier with the floors, the pick share per
// scarcity step, seasonal variants staying out of tier boxes out of
// season and coming back in season, set picks yielding out-of-season
// variants, and the newness boost at fixed dates.
func TestRulebook(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	b := rulebook.New()
	const n = 20_000

	b.Section(fmt.Sprintf("Rolls over %d seeded boxes per tier: rarity common..collector, IV mean, IV range", n))
	for _, tt := range []struct {
		name string
		tier Tier
	}{
		{"classic", Classic},
		{"rare", Rare},
		{"special", Special},
	} {
		stats.Seed(1)
		var rarity [6]int
		ivSum, ivLo, ivHi := 0.0, math.Inf(1), math.Inf(-1)
		for range n {
			c := Roll(tt.tier, cs["ruby"])
			rarity[c.Rarity]++
			ivSum += c.IndividualValue
			ivLo, ivHi = math.Min(ivLo, c.IndividualValue), math.Max(ivHi, c.IndividualValue)
			if c.Level != 1 || c.ExperiencePointsThreshold != c.GetNextLevelXP() || !c.Available {
				t.Fatalf("%s tier rolled a card at level %d", tt.name, c.Level)
			}
		}
		r := ""
		for _, k := range rarity {
			r += fmt.Sprintf(" %.2f%%", float64(k)*100/n)
		}
		b.Rule(tt.name, fmt.Sprintf("%s, %.1f, %.1f..%.1f", r, ivSum/n, ivLo, ivHi))
	}

	b.Section(fmt.Sprintf("Pick share per scarcity step over %d seeded picks (every card is scarcity 3 until the owner sets them)", n))
	now := mustTime(t, "2026-03-01")
	stats.Seed(1)
	var share [6]int
	for range n {
		share[Pick(cs, "", now).BaseScarcity()]++
	}
	for s := 1; s <= 5; s++ {
		b.Rule(fmt.Sprintf("scarcity %d", s), fmt.Sprintf("%.2f%%", float64(share[s])*100/n))
	}

	b.Section(fmt.Sprintf("Seasonal variants seen in %d classic picks", n))
	for _, d := range []string{"2026-03-01", "2026-07-15"} {
		now := mustTime(t, d)
		stats.Seed(1)
		seen := 0
		for range n {
			if Pick(cs, "", now).Parent != nil {
				seen++
			}
		}
		b.Rule(d, seen)
	}

	b.Section(fmt.Sprintf("Team RWBY set picks over %d seeded opens on 2026-03-01: share landing on out-of-season variants", n))
	now = mustTime(t, "2026-03-01")
	stats.Seed(1)
	variants := 0
	for range n {
		if c := Pick(cs, "Team RWBY", now); c.Parent != nil {
			variants++
		}
	}
	b.Rule("out-of-season variants", fmt.Sprintf("%.2f%%", float64(variants)*100/n))

	b.Section("Newness boost at fixed dates")
	fake := &cards.Card{ID: "fake", Name: "Fake", Scarcity: 3, Released: "2026-02-15"}
	b.Rule("released 2026-02-15 on 2026-03-01 (day 14)", EffectiveScarcity(fake, mustTime(t, "2026-03-01")))
	b.Rule("released 2026-02-15 on 2026-03-08 (day 21)", EffectiveScarcity(fake, mustTime(t, "2026-03-08")))

	rulebook.Check(t, "rules", b)
}
