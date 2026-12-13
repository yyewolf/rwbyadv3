package balance

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The Player model has no GoldStars field yet: another branch adds it, and
// GoldStars must skip the line until then.
func TestGoldStarsWithoutField(t *testing.T) {
	if stars, ok := GoldStars(nil); ok || stars != 0 {
		t.Fatalf("GoldStars(nil) = (%d, %v), want (0, false)", stars, ok)
	}

	player := &models.Player{}

	if stars, ok := GoldStars(player); ok || stars != 0 {
		t.Fatalf("GoldStars(&Player{}) = (%d, %v), want (0, false)", stars, ok)
	}
}
