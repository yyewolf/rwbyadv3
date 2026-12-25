package general

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/badges"
)

var embedTestNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// embedTestBadges is a veteran plus a fan of Team RWBY: one granted badge
// that shows but never counts, one earned badge.
func embedTestBadges() []badges.Earned {
	veteran, _ := badges.Get("veteran")
	rwby, _ := badges.Get("team-rwby")

	return []badges.Earned{
		{Badge: veteran, EarnedAt: embedTestNow},
		{Badge: rwby, EarnedAt: embedTestNow},
	}
}

// TestBadgeFields: every held badge gets one field, named "emoji **Name**",
// valued with its description and its earned date as <t:unix:d>.
func TestBadgeFields(t *testing.T) {
	fields := badgeFields(embedTestBadges())
	if len(fields) != 2 {
		t.Fatalf("got %d fields, want one per held badge", len(fields))
	}

	want := []struct{ name, description string }{
		{"🎖️ **Veteran**", "Played RWBY Adventures before v3."},
		{"🌹 **RWBY Fan**", "Has collected every member of Team RWBY."},
	}

	for i, w := range want {
		if fields[i].Name != w.name {
			t.Errorf("field %d name = %q, want %q", i, fields[i].Name, w.name)
		}
		if !strings.Contains(fields[i].Value, w.description) {
			t.Errorf("field %d value %q misses the description %q", i, fields[i].Value, w.description)
		}
		stamp := "<t:" + strconv.FormatInt(embedTestNow.Unix(), 10) + ":d>"
		if !strings.Contains(fields[i].Value, stamp) {
			t.Errorf("field %d value %q misses the earned date %q", i, fields[i].Value, stamp)
		}
	}
}

// TestBadgeFieldsNone: a player with no badges gets no fields; the embed
// falls back to a "None yet" placeholder.
func TestBadgeFieldsNone(t *testing.T) {
	if got := badgeFields(nil); got != nil {
		t.Errorf("badgeFields(nil) = %v, want none", got)
	}
	if got := badgeNone(); got != "None yet" {
		t.Errorf("badgeNone() = %q, want %q", got, "None yet")
	}
}

// TestBadgeCount: the title counts earned badges only, against the
// registry's earned total. Granted badges show but never count.
func TestBadgeCount(t *testing.T) {
	if got := badgeCount(embedTestBadges()); got != "1 / 7" {
		t.Errorf("badgeCount = %q, want %q (the granted veteran must not count)", got, "1 / 7")
	}

	if got := badgeCount(nil); got != "0 / 7" {
		t.Errorf("badgeCount(nil) = %q, want %q", got, "0 / 7")
	}
}
