package cards

import (
	"strings"
	"time"
)

// BaseScarcity returns the card's configured scarcity, or 3 when unset.
func (c *Card) BaseScarcity() int {
	if c.Scarcity == 0 {
		return 3
	}
	return c.Scarcity
}

// ReleasedAt returns the card's release date at UTC midnight: the one in its
// file, else the day it was released at run time. It reports false when the
// card has neither.
func (c *Card) ReleasedAt() (time.Time, bool) {
	if c.Released == "" {
		if at, ok := c.release(); ok {
			return at.UTC().Truncate(24 * time.Hour), true
		}
		return time.Time{}, false
	}

	t, err := time.Parse("2006-01-02", c.Released)
	if err != nil {
		return time.Time{}, false
	}

	return t, true
}

// SeasonKind returns the part of the card's ID after the last "/", or ""
// for a base card.
func (c *Card) SeasonKind() string {
	if i := strings.LastIndex(c.ID, "/"); i >= 0 {
		return c.ID[i+1:]
	}
	return ""
}

// Base returns the card's parent, or the card itself for a base card.
func (c *Card) Base() *Card {
	if c.Parent != nil {
		return c.Parent
	}
	return c
}
