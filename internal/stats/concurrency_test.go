package stats

import (
	"sync"
	"testing"
)

// TestRollsAreSafeTogether rolls from several goroutines, as the commands and
// the job workers do: the race detector fails it if the dice lose their lock.
func TestRollsAreSafeTogether(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 500 {
				RandN(0, 100)
				HasChance(50)
				Roll(NormalLootExp)
			}
		})
	}
	wg.Wait()
}
