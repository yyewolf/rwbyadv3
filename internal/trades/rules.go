// Package trades is the offer flow behind the trade Activity: a player offers
// cards and liens to another, who accepts, declines or counters. Offers are
// not locked while open; everything is checked again at accept.
package trades

import "time"

const (
	// MaxOpenTrades is how many offers a player may have pending at once.
	MaxOpenTrades = 5

	// MaxCardsPerSide is how many cards one side of an offer may hold.
	MaxCardsPerSide = 25

	// OfferLifetime is how long an offer stays open. Expiry is lazy: a
	// pending row past its expiry counts as expired everywhere.
	OfferLifetime = 7 * 24 * time.Hour

	// IntentLifetime is how long a "open the trade Activity" wish lives.
	IntentLifetime = 10 * time.Minute

	// OneOpenPerPair says two players share at most one open offer, in either
	// direction.
	OneOpenPerPair = true

	// TaxPercent is the cut taken from a trade. Trades are untaxed.
	TaxPercent = 0
)
