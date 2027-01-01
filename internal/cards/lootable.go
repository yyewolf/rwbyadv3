package cards

import (
	"sync/atomic"
	"time"
)

// releases are the held back cards put in the boxes while the bot runs, by
// base card id. It is replaced whole, so the picks read it without a lock.
var releases atomic.Pointer[map[string]time.Time]

// SetReleases replaces the cards released since their files were written.
func SetReleases(at map[string]time.Time) { releases.Store(&at) }

// release is when the card was released at run time. A variant follows its
// base card, unless its own file entry holds it back.
func (c *Card) release() (time.Time, bool) {
	m := releases.Load()
	if m == nil || (c.Parent != nil && c.Lootable != c.Parent.Lootable) {
		return time.Time{}, false
	}
	at, ok := (*m)[c.Base().ID]
	return at, ok
}

// IsLootable reports whether the card may come out of a loot box pick.
// Unset counts as lootable; a card or variant opts out with
// lootable: false until it is released (SetReleases). Unlootable cards stay
// in the loaded set, so owned copies keep rendering everywhere.
func (c *Card) IsLootable() bool {
	if c.Lootable == nil || *c.Lootable {
		return true
	}
	_, released := c.release()
	return released
}
