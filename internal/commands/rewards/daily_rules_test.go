package rewards

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the daily reward: how often it pays Liens and how
// much, per day of the weekly streak, over seeded draws.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Daily reward over 20000 seeded claims: Liens chance, min, mean, max")
	const n = 20_000
	for streak := int64(0); streak <= 8; streak++ {
		r := rand.New(rand.NewSource(1))
		paid, total, lo, hi := 0, 0, 1<<31, 0
		for range n {
			got := liensTotal(dailyLoot(r, streak))
			if got > 0 {
				paid++
				total += got
				lo, hi = min(lo, got), max(hi, got)
			}
		}
		b.Rule(fmt.Sprint("streak ", streak), fmt.Sprintf("%.1f%% %d %d %d", float64(paid)*100/n, lo, total/max(paid, 1), hi))
	}
	rulebook.Check(t, "daily_rules", b)
}
