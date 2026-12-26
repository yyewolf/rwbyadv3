package pve

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/duel"
)

// TestNewEngineRefusesNoRand: a forgotten random source fails at start,
// not as a zero source rolling the same Grimm forever.
func TestNewEngineRefusesNoRand(t *testing.T) {
	if _, err := NewEngine(Deps{DuelLib: &duel.Library{}}); err == nil {
		t.Fatal("NewEngine without Rand succeeded, want an error")
	}
}
