package drops

import (
	"testing"

	"github.com/yyewolf/lootkit"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the chat box drops: their odds and daily cap.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Chat box drops")
	b.Rule("drop chance per roll (per 1000)", ChancePermille)
	b.Rule("rare share of drops (%)", RarePct)
	b.Rule("drops per player per day", DailyCap)

	b.Section("Chat drop table")
	b.Lines(lootkit.Explain(dropTable()))

	rulebook.Check(t, "rules", b)
}
