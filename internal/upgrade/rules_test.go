package upgrade

import (
	"fmt"
	"math"
	"math/rand"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// fixedSource always returns the same Int63 value: 0 makes Float64 roll 0
// (always a hit), a value just under 1<<63 always misses.
type fixedSource int64

func (s fixedSource) Int63() int64 { return int64(s) }
func (fixedSource) Seed(int64)     {}

func alwaysHit() *rand.Rand  { return rand.New(fixedSource(0)) }
func alwaysMiss() *rand.Rand { return rand.New(fixedSource(1<<63 - 1<<52)) }

func TestFeeCenti(t *testing.T) {
	if got := Fee(0); got != 5000 {
		t.Errorf("Fee(0) = %d, want 5000", got)
	}
	if got := Fee(100); got != 5600 {
		t.Errorf("Fee(100) = %d, want 5600", got)
	}
	if got := Fee(1499); got != int64(math.Round(5000*math.Pow(1.12, 14.99)/10))*10 {
		t.Errorf("Fee(1499) = %d, want the rounded fee of EV 14.99", got)
	}
	for centi := 0; centi <= EVCap; centi++ {
		if got := Fee(centi); got%10 != 0 {
			t.Errorf("Fee(%d) = %d, want a multiple of 10", centi, got)
		}
	}
}

func TestHitChance(t *testing.T) {
	if got := HitChance(0, 0); got != 0.55 {
		t.Errorf("HitChance(0, 0) = %v, want 0.55", got)
	}
	for _, tc := range []struct {
		centi, push int
		want        float64
	}{
		{1400, 0, 0.242},
		{0, 1, 0.385},
	} {
		if got := HitChance(tc.centi, tc.push); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("HitChance(%d, %d) = %v, want %v", tc.centi, tc.push, got, tc.want)
		}
	}
}

// TestGainRange pins the random gain of a hit: within its EV range, at
// least one centi, and the big flag following the roll's uniform factor.
func TestGainRange(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for range 10_000 {
		gain, _ := Gain(rng, 0)
		if gain < 50 || gain > 200 {
			t.Fatalf("gain at EV 0 = %d, want within 50..200", gain)
		}
	}
	for range 10_000 {
		gain, _ := Gain(rng, 1400)
		if gain < 15 || gain > 60 {
			t.Fatalf("gain at EV 14 = %d, want within 15..60 (factor 0.3)", gain)
		}
	}
	for range 10_000 {
		gain, _ := Gain(rng, 1499)
		if gain < 1 {
			t.Fatalf("gain at centi 1499 = %d, want at least 1", gain)
		}
	}

	// Recompute every roll from a twin generator: the gain is the rounded
	// factor shrunk by the card's EV, big from the top quarter of the roll.
	roll := rand.New(rand.NewSource(42))
	twin := rand.New(rand.NewSource(42))
	for range 10_000 {
		gain, big := Gain(roll, 0)
		factor := GainMin + (GainMax-GainMin)*twin.Float64()
		if want := int(math.Round(100 * factor)); gain != want {
			t.Fatalf("gain = %d, want %d (factor %v)", gain, want, factor)
		}
		if big != (factor >= BigGain) {
			t.Fatalf("big = %v, want %v for factor %v", big, factor >= BigGain, factor)
		}
	}
}

func TestPushClipsAtCap(t *testing.T) {
	s, step, _ := State{StartEV: EVCap - 10}.Push(alwaysHit())
	if step != StepCapped {
		t.Errorf("step = %v, want StepCapped", step)
	}
	if s.Unbanked > 10 {
		t.Errorf("Unbanked = %d, want at most 10 so StartEV+Unbanked stays at the cap", s.Unbanked)
	}
}

func TestMissDropsUnbanked(t *testing.T) {
	s, step, _ := State{StartEV: 300, Unbanked: 200, Pushes: 2}.Push(alwaysMiss())
	if step != StepMiss {
		t.Errorf("step = %v, want StepMiss", step)
	}
	if s.Unbanked != 0 {
		t.Errorf("Unbanked = %d, want 0", s.Unbanked)
	}
}

func TestBankingEachHitIsCheapest(t *testing.T) {
	one, two := AverageCostToMax(1, 2000, 1), AverageCostToMax(2, 2000, 1)
	if one >= two {
		t.Errorf("banking after every hit (%.0f) should cost less than banking after 2 (%.0f)", one, two)
	}
}

// TestRulebook pins the constants, the fee table, the odds per card EV and
// per push, the gain ranges, and the seeded mean cost of taking a card from
// EV 0 to the cap.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")

	b.Section("Entry fee")
	for ev := 0; ev <= 14; ev++ {
		b.Rule(fmt.Sprintf("fee at EV %d", ev), Fee(ev*100))
	}

	b.Section("First push odds by card EV")
	for ev := 0; ev <= 14; ev++ {
		b.Rule(fmt.Sprintf("odds at EV %d", ev), fmt.Sprintf("%.1f%%", 100*HitChance(ev*100, 0)))
	}

	b.Section("Odds by push number")
	for _, ev := range []int{0, 7, 14} {
		for push := 0; push <= 4; push++ {
			b.Rule(fmt.Sprintf("push %d at EV %d", push, ev), fmt.Sprintf("%.1f%%", 100*HitChance(ev*100, push)))
		}
	}

	b.Section("Gain per hit (centi, min..max)")
	for _, ev := range []int{0, 7, 14} {
		fall := math.Max(GainFloor, 1-float64(ev)/GainFalloff)
		b.Rule(fmt.Sprintf("gain range at EV %d", ev),
			fmt.Sprintf("%d..%d", int(math.Round(100*GainMin*fall)), int(math.Round(100*GainMax*fall))))
	}

	b.Section("Average cost to max, EV 0 to cap (seeded simulation)")
	one, two := AverageCostToMax(1, 10_000, 1), AverageCostToMax(2, 10_000, 1)
	b.Rule("bank after every hit", fmt.Sprintf("%.0f Ⱡ", one))
	b.Rule("bank after 2 hits", fmt.Sprintf("%.0f Ⱡ", two))
	b.Rule("one EV point from EV 0 (fee / first push odds)", fmt.Sprintf("%.0f Ⱡ", float64(Fee(0))/HitChance(0, 0)))
	rulebook.Check(t, "rules", b)

	if one < 1_050_000 || one > 1_270_000 {
		t.Errorf("bank-after-1 mean cost = %.0f, want about 1.16M", one)
	}
	if two <= one {
		t.Errorf("bank-after-2 mean cost %.0f should exceed bank-after-1 %.0f", two, one)
	}
}
