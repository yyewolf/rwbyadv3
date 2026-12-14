package duels

import (
	"strings"
	"testing"
)

// TestLegacyNoticePointsToJoin: old move buttons answer with where to play now.
func TestLegacyNoticePointsToJoin(t *testing.T) {
	if !strings.Contains(legacyNotice, "Join duel") || !strings.Contains(legacyNotice, "Activity") {
		t.Errorf("legacy notice %q does not point to the Activity's Join duel button", legacyNotice)
	}
}
