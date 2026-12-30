package duels

import (
	"fmt"
	"sync"
	"time"

	"uuid"
)

// Payout is what a finished fight paid one fighter, for the Activity's end
// screen. Notes explain a missing or reduced reward.
type Payout struct {
	Liens    int64
	CardXP   int64
	PlayerXP int64
	Notes    []string
}

// payoutTTL is how long a payout is kept: far longer than an end screen or a
// reconnect into it.
const payoutTTL = 10 * time.Minute

// Payouts keeps the payouts of the fights that just ended. Rewards are
// granted once and not stored on the fight, but the end screen is rendered
// from the row, possibly several times. The zero value is ready to use.
//
// Put it inside the transaction that finishes the fight: a viewer's poll may
// see the finished row the moment it commits, and the end screen is sent only
// once. A transaction that fails after the Put leaves an entry nobody reads,
// since the fight did not end, and the real end overwrites it.
type Payouts struct {
	mu sync.Mutex
	m  map[uuid.UUID]payoutEntry
}

type payoutEntry struct {
	sides [2]Payout
	at    time.Time
}

// Put keeps what a fight paid each side and drops the entries past their
// time, so the map stays bounded.
func (p *Payouts) Put(id uuid.UUID, sides [2]Payout) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, v := range p.m {
		if now.Sub(v.at) > payoutTTL {
			delete(p.m, k)
		}
	}
	if p.m == nil {
		p.m = map[uuid.UUID]payoutEntry{}
	}
	p.m[id] = payoutEntry{sides: sides, at: now}
}

// Of is what a fight paid a side. It is empty for a spectator and for a
// fight that ended too long ago or before a restart.
func (p *Payouts) Of(id uuid.UUID, side int) Payout {
	if side < 0 || side > 1 {
		return Payout{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.m[id].sides[side]
}

// CappedNote and QuitNote say why a fighter was paid nothing.
const (
	CappedNote = "Daily reward limit reached, no rewards."
	QuitNote   = "No rewards for giving up."
	// BrokenNote is a fight that ended because a card changed under it.
	BrokenNote = "The fight could not continue: a card changed under it."
)

// ReducedNotes explains a reduced share, nil for a full one.
func ReducedNotes(percent int64) []string {
	if percent == 0 || percent >= 100 {
		return nil
	}
	return []string{fmt.Sprintf("Paid at %d%%: rewards shrink after a few fights a day.", percent)}
}

// bothNoted is a fight that paid nobody, for the same reason.
func bothNoted(note string) [2]Payout {
	return [2]Payout{{Notes: []string{note}}, {Notes: []string{note}}}
}

// payouts splits the rewards between the two sides.
func (r Rewards) payouts(winner Side) [2]Payout {
	won := Payout{
		Liens: r.WinnerLiens, CardXP: r.WinnerCardXP, PlayerXP: r.WinnerPlayerXP,
		Notes: ReducedNotes(r.WinnerPercent),
	}
	if r.WinnerCapped {
		won = Payout{Notes: []string{CappedNote}}
	}
	lost := Payout{CardXP: r.LoserCardXP, Notes: ReducedNotes(r.LoserPercent)}
	switch {
	case r.LoserQuit:
		lost = Payout{Notes: []string{QuitNote}}
	case r.LoserCapped:
		lost = Payout{Notes: []string{CappedNote}}
	}

	var out [2]Payout
	out[winner], out[1-winner] = won, lost
	return out
}
