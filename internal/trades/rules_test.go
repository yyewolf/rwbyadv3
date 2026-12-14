package trades

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the trade rules.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Trades")
	b.Rule("open offers per player", MaxOpenTrades)
	b.Rule("offer lifetime (days)", int(OfferLifetime.Hours()/24))
	if OneOpenPerPair {
		b.Rule("one open offer per pair (either direction)", "yes")
	}
	b.Rule("cards per side of an offer", MaxCardsPerSide)
	b.Rule("trade tax (%)", TaxPercent)
	b.Rule("intent lifetime (minutes)", int(IntentLifetime.Minutes()))
	rulebook.Check(t, "rules", b)
}
