package profile

import (
	"slices"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/models"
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

// TestStatusLines: the banner shows the dungeon reset and an XP boost's
// time left, to the minute rounded up, and nothing once they are over.
func TestStatusLines(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	boost := now.Add(41*time.Minute + 10*time.Second)
	p := &models.Player{XPBoostUntil: &boost}

	got := statusLines(p, &models.PlayerDungeonState{Reset: now.Add(3*time.Hour + 20*time.Minute)}, now)
	want := []string{"Dungeons back in 3h 20m", "XP boost 42m left"}
	if !slices.Equal(got, want) {
		t.Errorf("statusLines = %q, want %q", got, want)
	}

	if got := statusLines(&models.Player{}, &models.PlayerDungeonState{Reset: now.Add(-time.Minute)}, now); len(got) != 0 {
		t.Errorf("statusLines with nothing running = %q", got)
	}

	if got := shortDuration(50 * time.Hour); got != "2d 2h" {
		t.Errorf("shortDuration(50h) = %q", got)
	}
}
