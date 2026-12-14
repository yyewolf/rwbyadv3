package lootbox

import (
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Newness fades over the card's first three weeks: +2 scarcity for the
// first 14 days after released (day 0 to 13), +1 for the next 7 (day 14
// to 20), then nothing. The boost is capped at 5, and computed at open
// time from now, so there is no cron and no stored state.
const (
	newnessStrongDays = 14
	newnessFadeDays   = 7
	scarcityCap       = 5
)

// EffectiveScarcity is the card's pick scarcity at now: the configured
// scarcity plus the fading newness boost, capped at 5. Cards without a
// release date never get a boost.
func EffectiveScarcity(c *cards.Card, now time.Time) int {
	base := c.BaseScarcity()

	released, ok := c.ReleasedAt()
	if !ok {
		return base
	}

	days := int(now.Sub(released).Hours() / 24)
	if days < 0 {
		// Not released yet: no boost until day 0.
		return base
	}

	boost := 0
	switch {
	case days < newnessStrongDays:
		boost = 2
	case days < newnessStrongDays+newnessFadeDays:
		boost = 1
	}

	s := base + boost
	if s > scarcityCap {
		s = scarcityCap
	}
	return s
}

// Weight maps a scarcity to its pick weight. A missing or unknown value
// counts as the default scarcity 3.
func Weight(scarcity int) int {
	switch scarcity {
	case 1:
		return 8
	case 2:
		return 6
	case 3:
		return 4
	case 4:
		return 3
	case 5:
		return 2
	default:
		return 4
	}
}
