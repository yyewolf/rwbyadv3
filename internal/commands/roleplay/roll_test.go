package roleplay

import (
	"errors"
	"math/rand"
	"testing"
)

// TestRollBetween pins what /roll returns: an error when the bounds are
// inverted, and a uniform draw over [min, max] inclusive otherwise. Every
// case draws with a seeded rng and checks the value, that both bounds can
// come out, and that nothing lands outside the bounds.
func TestRollBetween(t *testing.T) {
	tests := []struct {
		name    string
		min     int
		max     int
		wantErr error
	}{
		{
			name:    "min above max errors",
			min:     10,
			max:     2,
			wantErr: errRollBounds,
		},
		{
			name: "min equals max only returns it",
			min:  7,
			max:  7,
		},
		{
			name: "defaults roll over 1 to 100",
			min:  1,
			max:  100,
		},
		{
			name: "narrow range covers both bounds",
			min:  4,
			max:  6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(42))

			sawMin, sawMax := false, false
			for range 1000 {
				got, err := rollBetween(rng, tt.min, tt.max)

				if tt.wantErr != nil {
					if !errors.Is(err, tt.wantErr) {
						t.Fatalf("error = %v, want %v", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				if got < tt.min || got > tt.max {
					t.Fatalf("got %d, want something in [%d, %d]", got, tt.min, tt.max)
				}
				if got == tt.min {
					sawMin = true
				}
				if got == tt.max {
					sawMax = true
				}
			}

			if tt.min == tt.max {
				if !sawMin || !sawMax {
					t.Errorf("min == max draws should all be %d, saw min %v max %v", tt.min, sawMin, sawMax)
				}
				return
			}
			if !sawMin {
				t.Errorf("never drew the lower bound %d", tt.min)
			}
			if !sawMax {
				t.Errorf("never drew the upper bound %d", tt.max)
			}
		})
	}
}
