package trades

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the trade limits.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Trades")
	b.Rule("open trades a player may offer at once", maxOpenTrades)
	rulebook.Check(t, "rules", b)
}
