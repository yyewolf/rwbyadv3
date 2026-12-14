package live

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestPlayableStatuses: only a duel with a fight, running or over, can be
// opened by id; the others would fail to render and loop the reconnect.
func TestPlayableStatuses(t *testing.T) {
	for status, want := range map[models.DuelStatus]bool{
		models.DuelActive:   true,
		models.DuelFinished: true,
		models.DuelPending:  false,
		models.DuelDeclined: false,
		models.DuelExpired:  false,
	} {
		if got := playable(status); got != want {
			t.Errorf("playable(%q) = %v, want %v", status, got, want)
		}
	}
}
