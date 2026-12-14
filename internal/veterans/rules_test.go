package veterans

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the welcome-back pack: its constants — box counts,
// liens, claim window — and the main sets the special box rolls from.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("The welcome-back pack")
	b.Consts(t, ".")
	b.Rule("main sets", MainSets)

	rulebook.Check(t, "rules", b)
}
