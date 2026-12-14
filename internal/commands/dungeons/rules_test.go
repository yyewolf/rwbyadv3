package dungeons

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

// TestRulebook pins how long a player's dungeons take to come back.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Dungeon refill window by mode")
	for _, m := range []values.Mode{values.Prod, values.Preprod, values.Dev} {
		b.Rule(string(m), resetWindow(m))
	}
	rulebook.Check(t, "rules", b)
}
