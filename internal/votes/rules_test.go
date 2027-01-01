package votes

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebookStreak pins the vote streak: a vote within a day of the last
// one extends it, a later one starts over.
func TestRulebookStreak(t *testing.T) {
	b := rulebook.New()
	b.Section("Vote streak from 4 after the last vote")
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, ago := range []time.Duration{time.Hour, 12 * time.Hour, 24 * time.Hour, 24*time.Hour + time.Second, 48 * time.Hour} {
		b.Rule(fmt.Sprint(ago, " later"), nextStreak(4, now.Add(-ago), now))
	}
	b.Rule("first vote ever", nextStreak(0, time.Time{}, now))
	rulebook.Check(t, "streak_rules", b)
}

// TestRulebookReward pins a vote's reward: how often it pays Liens and how
// much, per day of the weekly streak, over seeded draws.
func TestRulebookReward(t *testing.T) {
	b := rulebook.New()
	b.Section("Daily reward over 20000 seeded claims: Liens chance, min, mean, max")
	const n = 20_000
	for streak := int64(0); streak <= 8; streak++ {
		seed(1)
		paid, total, lo, hi := 0, 0, 1<<31, 0
		for range n {
			got := int(roll(seeded, streak).Liens)
			if got > 0 {
				paid++
				total += got
				lo, hi = min(lo, got), max(hi, got)
			}
		}
		b.Rule(fmt.Sprint("streak ", streak), fmt.Sprintf("%.1f%% %d %d %d", float64(paid)*100/n, lo, total/max(paid, 1), hi))
	}
	b.Section("Daily table on streak days 1 and 7")
	b.Lines(lootkit.Explain(table(0)))
	b.Lines(lootkit.Explain(table(6)))
	rulebook.Check(t, "reward_rules", b)
}
