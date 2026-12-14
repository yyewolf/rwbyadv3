package topgg

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the vote streak: a vote within a day of the last one
// extends it, a later one starts over.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Vote streak from 4 after the last vote")
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, ago := range []time.Duration{time.Hour, 12 * time.Hour, 24 * time.Hour, 24*time.Hour + time.Second, 48 * time.Hour} {
		b.Rule(fmt.Sprint(ago, " later"), nextStreak(4, now.Add(-ago), now))
	}
	b.Rule("first vote ever", nextStreak(0, time.Time{}, now))
	rulebook.Check(t, "rules", b)
}
