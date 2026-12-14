package daily

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/loots"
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
			items := dailyLoot(r, streak)
			got := 0
			for _, it := range items {
				// The handler pays only loots; the table's Nothing entries
				// may be left in the list.
				if l, ok := it.(*loots.Liens); ok {
					got += l.Amount
				}
			}
			if got > 0 {
				paid++
				total += got
				lo, hi = min(lo, got), max(hi, got)
			}
		}
		b.Rule(fmt.Sprint("streak ", streak), fmt.Sprintf("%.1f%% %d %d %d", float64(paid)*100/n, lo, total/max(paid, 1), hi))
	}
	rulebook.Check(t, "rules", b)
}
