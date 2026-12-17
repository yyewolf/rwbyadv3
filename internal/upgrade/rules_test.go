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

func TestFeeTable(t *testing.T) {
	for _, tc := range []struct {
		ev   int
		want int64
	}{
		{0, 5000},
		{5, 12442},
		{10, 30959},
		{14, 64196},
	} {
		if got := Fee(tc.ev); got != tc.want {
			t.Errorf("Fee(%d) = %d, want %d", tc.ev, got, tc.want)
		}
	}
}

func TestHitChance(t *testing.T) {
	if got := HitChance(0, 0); got != 0.55 {
		t.Errorf("HitChance(0, 0) = %v, want 0.55", got)
	}
	for _, tc := range []struct {
		ev, push int
		want     float64
	}{
		{14, 0, 0.242},
		{0, 1, 0.385},
	} {
		if got := HitChance(tc.ev, tc.push); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("HitChance(%d, %d) = %v, want %v", tc.ev, tc.push, got, tc.want)
		}
	}
}

func TestPushNeverExceedsCap(t *testing.T) {
	s, step := State{StartEV: EVCap - 1}.Push(alwaysHit())
	if step != StepCapped {
		t.Errorf("step = %v, want StepCapped", step)
	}
	if s.Unbanked != 1 {
		t.Errorf("Unbanked = %d, want 1", s.Unbanked)
	}
}

func TestMissDropsUnbanked(t *testing.T) {
	s, step := State{StartEV: 3, Unbanked: 2, Pushes: 2}.Push(alwaysMiss())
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
// per push, and the seeded mean cost of taking a card from EV 0 to the cap.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")

	b.Section("Entry fee")
	for ev := 0; ev < EVCap; ev++ {
		b.Rule(fmt.Sprintf("fee at EV %d", ev), Fee(ev))
	}

	b.Section("First push odds by card EV")
	for ev := 0; ev < EVCap; ev++ {
		b.Rule(fmt.Sprintf("odds at EV %d", ev), fmt.Sprintf("%.1f%%", 100*HitChance(ev, 0)))
	}

	b.Section("Odds by push number")
	for _, ev := range []int{0, 7, 14} {
		for push := 0; push <= 4; push++ {
			b.Rule(fmt.Sprintf("push %d at EV %d", push, ev), fmt.Sprintf("%.1f%%", 100*HitChance(ev, push)))
		}
	}

	b.Section("Average cost to max, EV 0 to cap (seeded simulation)")
	one, two := AverageCostToMax(1, 10_000, 1), AverageCostToMax(2, 10_000, 1)
	b.Rule("bank after every hit", fmt.Sprintf("%.0f Ⱡ", one))
	b.Rule("bank after 2 hits", fmt.Sprintf("%.0f Ⱡ", two))
	b.Rule("one EV point from EV 0 (fee / first push odds)", fmt.Sprintf("%.0f Ⱡ", float64(Fee(0))/HitChance(0, 0)))
	rulebook.Check(t, "rules", b)

	if one < 1_000_000 || one > 1_300_000 {
		t.Errorf("bank-after-1 mean cost = %.0f, want about 1.15M", one)
	}
	if two <= one {
		t.Errorf("bank-after-2 mean cost %.0f should exceed bank-after-1 %.0f", two, one)
	}
}
