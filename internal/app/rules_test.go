package app

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins when the periodic jobs reset the daily counters,
// refill dungeons and sweep idle runs.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")
	rulebook.Check(t, "rules", b)
}
