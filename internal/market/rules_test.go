package market

import (
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the market: the listing tax, the bid floor and the
// anti-snipe extensions.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Listings: seller's share by price")
	for _, p := range []int64{1, 2, 7, 8, 100, 1000, 12345} {
		b.Rule(fmt.Sprint("price ", p), SellerShare(p))
	}

	b.Section("Auctions")
	b.Rule("lowest opening bid", MinBid(0))
	b.Rule("lowest bid over 1000", MinBid(1000))
	for n := 0; n <= 8; n++ {
		b.Rule(fmt.Sprintf("extension window after %d extension(s)", n), extensionWindow(n))
	}

	rulebook.Check(t, "rules", b)
}
