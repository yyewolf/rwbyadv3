package notifications

import "testing"

// TestRegisterWorkersRefusesNoRand: a forgotten random source panics at
// start, before any worker runs.
func TestRegisterWorkersRefusesNoRand(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("RegisterWorkers without Rand did not panic")
		}
	}()
	RegisterWorkers(nil, Deps{})
}
