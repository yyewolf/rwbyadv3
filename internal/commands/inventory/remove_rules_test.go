package inventory

import (
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins what releasing a card pays, by level and rarity.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Release payout (Ⱡ) by level and rarity 0..5")
	for _, lvl := range []int64{1, 10, 50, 100, 500} {
		row := ""
		for r := 0; r <= 5; r++ {
			row += fmt.Sprintf(" %d", Payout(&models.Card{Level: lvl, Rarity: r}))
		}
		b.Rule(fmt.Sprint("level ", lvl), row[1:])
	}
	rulebook.Check(t, "remove_rules", b)
}
