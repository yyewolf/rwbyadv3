package events

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins what chatting pays and how often.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")
	rulebook.Check(t, "rules", b)
}
