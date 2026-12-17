package monitor

import (
	"context"
	"math"
	"testing"

	"github.com/riverqueue/river"
)

// TestAltsWorkerKind pins the job kind the registration in the app relies on.
func TestAltsWorkerKind(t *testing.T) {
	if kind := (AltsArgs{}).Kind(); kind != "monitor_alts" {
		t.Fatalf("AltsArgs.Kind() = %q, want monitor_alts", kind)
	}
	if _, ok := any(AltsArgs{}).(river.JobArgs); !ok {
		t.Fatal("AltsArgs does not implement river.JobArgs")
	}
}

// TestScore pins the alt-farming score over its table: the one-way share of
// what a giver sent, the share of their own income it was, the weakness
// signals, and their product.
func TestScore(t *testing.T) {
	tests := []struct {
		name            string
		in              PairSignals
		wantScore       float64
		wantOneWay      float64
		wantIncomeShare float64
	}{
		// A brand-new account sending everything it has to one receiver:
		// every weakness signal fires, so the score doubles.
		{
			name:            "pure funnel from a new account",
			in:              PairSignals{Given: 10000, Received: 0, GiverIncome: 10000, GiverAgeDays: 3, GiverLevel: 2, GiverDaysActive: 2},
			wantScore:       2.0,
			wantOneWay:      1,
			wantIncomeShare: 1,
		},
		// Whatever is sent comes straight back: not a one-way flow.
		{
			name:            "balanced flow",
			in:              PairSignals{Given: 10000, Received: 10000, GiverIncome: 10000, GiverAgeDays: 3, GiverLevel: 2, GiverDaysActive: 2},
			wantScore:       0,
			wantOneWay:      0,
			wantIncomeShare: 1,
		},
		// An established, active giver sending a small slice of a large
		// income: no weakness, score is one-way times income share.
		{
			name:            "established giver",
			in:              PairSignals{Given: 10000, Received: 2000, GiverIncome: 40000, GiverAgeDays: 400, GiverLevel: 50, GiverDaysActive: 30},
			wantScore:       0.2,
			wantOneWay:      0.8,
			wantIncomeShare: 0.25,
		},
		// Nothing given: nothing scored, not even when the income is 0 too.
		{
			name:            "no flow",
			in:              PairSignals{Given: 0, Received: 0, GiverIncome: 0, GiverAgeDays: 3, GiverLevel: 2, GiverDaysActive: 2},
			wantScore:       0,
			wantOneWay:      0,
			wantIncomeShare: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score, oneWay, incomeShare := Score(tt.in)

			for _, c := range []struct {
				name      string
				got, want float64
			}{
				{"score", score, tt.wantScore},
				{"oneWay", oneWay, tt.wantOneWay},
				{"incomeShare", incomeShare, tt.wantIncomeShare},
			} {
				if math.Abs(c.got-c.want) > 1e-9 {
					t.Errorf("%s = %v, want %v (signals %+v)", c.name, c.got, c.want, tt.in)
				}
			}
		})
	}
}

// TestCardValue pins the card value lookup: the type's recent median sale
// price when the price map has it, otherwise the rarity default.
func TestCardValue(t *testing.T) {
	prices := map[string]int64{"ruby": 8000}

	if got := CardValue(context.Background(), nil, "ruby", 2, prices); got != 8000 {
		t.Errorf("CardValue(ruby) = %d, want the map's 8000", got)
	}
	if got := CardValue(context.Background(), nil, "weiss", 4, prices); got != rarityDefault[4] {
		t.Errorf("CardValue(weiss, rarity 4) = %d, want the rarity default %d", got, rarityDefault[4])
	}
	if got := CardValue(context.Background(), nil, "jaune", 0, nil); got != rarityDefault[0] {
		t.Errorf("CardValue(jaune, rarity 0, no map) = %d, want the rarity default %d", got, rarityDefault[0])
	}
}
