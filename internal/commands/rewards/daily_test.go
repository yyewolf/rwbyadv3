package rewards

import (
	"strings"
	"testing"
	"time"
)

// TestNextVote: before the cooldown the player waits, after it the streak
// holds for the rest of the day, then it ends.
func TestNextVote(t *testing.T) {
	last := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		after time.Duration
		want  string
	}{
		{time.Hour, "You can vote again <t:"},
		{12 * time.Hour, "Your streak ends <t:"},
		{24 * time.Hour, "Your streak ends <t:"},
		{25 * time.Hour, "Your streak ended"},
	} {
		if got := nextVote(last, last.Add(tc.after)); !strings.Contains(got, tc.want) {
			t.Errorf("%v after the vote: %q, want it to contain %q", tc.after, got, tc.want)
		}
	}
}
