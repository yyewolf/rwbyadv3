package profile

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/badges"
)

// TestBadgeLine: the profile's Badges field shows the held badges' emojis
// joined by spaces, or "None yet" when the player holds none.
func TestBadgeLine(t *testing.T) {
	veteran, ok := badges.Get("veteran")
	if !ok {
		t.Fatal("the registry lost the veteran badge")
	}
	rwby, ok := badges.Get("team-rwby")
	if !ok {
		t.Fatal("the registry lost the team-rwby badge")
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	held := []badges.Earned{
		{Badge: veteran, EarnedAt: now},
		{Badge: rwby, EarnedAt: now},
	}

	if got := badgeLine(held); got != "🎖️ 🌹" {
		t.Errorf("badgeLine = %q, want %q", got, "🎖️ 🌹")
	}

	if got := badgeLine(nil); got != "None yet" {
		t.Errorf("badgeLine(nil) = %q, want %q", got, "None yet")
	}
}
