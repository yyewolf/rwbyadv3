package rewards

import (
	"fmt"
	"testing"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/dice"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the daily reward: how often it pays Liens and how
// much, per day of the weekly streak, over seeded draws.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Daily reward over 20000 seeded claims: Liens chance, min, mean, max")
	const n = 20_000
	for streak := int64(0); streak <= 8; streak++ {
		dice.Seed(1)
		paid, total, lo, hi := 0, 0, 1<<31, 0
		for range n {
			got := dailyLiens(dice.Source(), streak)
			if got > 0 {
				paid++
				total += got
				lo, hi = min(lo, got), max(hi, got)
			}
		}
		b.Rule(fmt.Sprint("streak ", streak), fmt.Sprintf("%.1f%% %d %d %d", float64(paid)*100/n, lo, total/max(paid, 1), hi))
	}
	b.Section("Daily table on streak days 1 and 7")
	b.Lines(lootkit.Explain(dailyTable(0)))
	b.Lines(lootkit.Explain(dailyTable(6)))
	rulebook.Check(t, "daily_rules", b)
}
