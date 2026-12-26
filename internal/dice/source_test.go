package dice

import (
	"sync"
	"testing"
)

func TestSourceReplays(t *testing.T) {
	draw := func() []uint64 {
		Seed(1)
		out := make([]uint64, 5)
		for i := range out {
			out[i] = Source().Uint64()
		}
		return out
	}
	a, b := draw(), draw()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("draw %d after Seed(1): %d then %d", i, a[i], b[i])
		}
	}
}

// TestSourceConcurrent rolls the shared dice from many goroutines, as chat
// drops, level ups and box opens do; run it with -race.
func TestSourceConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			src := Source()
			for range 1000 {
				src.Uint64()
			}
		})
	}
	wg.Wait()
}
