package api

import (
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the market: the listing tax, the bid floor, the
// anti-snipe extensions and the page sizes.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Listings: seller's share by price")
	for _, p := range []int64{1, 2, 7, 8, 100, 1000, 12345} {
		b.Rule(fmt.Sprint("price ", p), sellerShare(p))
	}
	b.Rule("listings per page", listingsPerPage)

	b.Section("Auctions")
	b.Rule("lowest opening bid", minBid(0))
	b.Rule("lowest bid over 1000", minBid(1000))
	for n := 0; n <= 8; n++ {
		b.Rule(fmt.Sprintf("extension window after %d extension(s)", n), extensionWindow(n))
	}
	b.Rule("auctions per page", auctionsPerPage)

	rulebook.Check(t, "rules", b)
}
