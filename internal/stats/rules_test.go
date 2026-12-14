package stats

import (
	"fmt"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the dice: their parameters and, on a fixed seed, how
// their rolls spread over the IV deciles and the six rarities.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Dice")
	for _, d := range []struct {
		name string
		die  Dice
	}{
		{"normal IV die", NormalLootDie}, {"rare IV die", RareLootDie}, {"limited IV die", LimitedLootDie},
		{"normal rarity die", NormalLootExp}, {"rare rarity die", RareLootExp}, {"limited rarity die", LimitedLootExp},
		{"reconciliation die", reconciliation},
	} {
		b.Rule(d.name, fmt.Sprintf("%T%+v", d.die, d.die))
	}
	b.Rule("a roll is folded back into [0, 100] with the reconciliation die", true)

	const n = 100_000
	b.Section(fmt.Sprintf("IV spread by decile over %d seeded rolls", n))
	for _, d := range []struct {
		name string
		die  Dice
	}{{"normal", NormalLootDie}, {"rare", RareLootDie}, {"limited", LimitedLootDie}} {
		Seed(1)
		var buckets [10]int
		for range n {
			v := Roll(d.die)
			buckets[min(int(v/10), 9)]++
		}
		b.Rule(d.name, pct(buckets[:], n))
	}

	b.Section(fmt.Sprintf("Rarity spread (common..collector) over %d seeded rolls", n))
	for _, d := range []struct {
		name string
		die  Dice
	}{{"normal", NormalLootExp}, {"rare", RareLootExp}, {"limited", LimitedLootExp}} {
		Seed(1)
		var buckets [7]int // index 0 is rarity -1, a roll of exactly 0
		for range n {
			rarity := int(math.Ceil(Roll(d.die)/(100.0/6.0)) - 1)
			buckets[rarity+1]++
		}
		b.Rule(d.name, pct(buckets[1:], n))
		b.Rule(d.name+" rarity -1 (a roll of exactly 0)", buckets[0])
	}

	b.Section("Helpers")
	Seed(1)
	hits := 0
	for range n {
		if HasChance(0.25) {
			hits++
		}
	}
	b.Rule("HasChance(0.25) is true this often", fmt.Sprintf("%.1f%%", float64(hits)*100/n))
	for _, p := range []float64{0, 1, 6.5, 12.5} {
		Seed(1)
		hits := 0
		for range 1000 {
			if HasChance(p) {
				hits++
			}
		}
		b.Rule(fmt.Sprintf("HasChance(%g) true out of 1000", p), hits)
	}
	Seed(1)
	seen := map[int]bool{}
	for range 1000 {
		seen[RandN(3, 6)] = true
	}
	b.Rule("RandN(3, 6) yields", fmt.Sprint(seen[2], seen[3], seen[4], seen[5], seen[6]))

	rulebook.Check(t, "rules", b)
}

func pct(buckets []int, n int) string {
	s := ""
	for i, c := range buckets {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("%.2f%%", float64(c)*100/float64(n))
	}
	return s
}
