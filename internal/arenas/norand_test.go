package arenas

import "testing"

// TestNewRefusesNoRand: a forgotten random source panics at start.
func TestNewRefusesNoRand(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New without Rand did not panic")
		}
	}()
	New(Deps{})
}
