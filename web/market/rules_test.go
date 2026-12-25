package market

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the market's page sizes.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Pages")
	b.Rule("listings per page", listingsPerPage)
	b.Rule("auctions per page", auctionsPerPage)
	rulebook.Check(t, "rules", b)
}
