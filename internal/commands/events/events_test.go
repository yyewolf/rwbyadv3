package events

import "testing"

// A player's drop roll has its own throttle: the XP one, firing every
// second, must not let them roll that often.
func TestThrottles(t *testing.T) {
	var xp, drop int
	for range 2 {
		getRate("thrower").Do(func() { xp++ })
		getDropRate("thrower").Do(func() { drop++ })
	}
	if xp != 1 || drop != 1 {
		t.Fatalf("back-to-back messages: %d XP and %d drop rolls, want 1 and 1", xp, drop)
	}
	if xpRates.interval != messageXPInterval || dropRates.interval != dropRollInterval {
		t.Fatalf("intervals = %v, %v", xpRates.interval, dropRates.interval)
	}
}
