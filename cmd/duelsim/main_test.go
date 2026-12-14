package main

import (
	"bytes"
	"flag"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
)

func TestFightPrintsEventsAndResult(t *testing.T) {
	var out bytes.Buffer
	code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "beta", "--seed", "1"}, &out)
	if code != 0 {
		t.Fatalf("fight exited %d, output:\n%s", code, out.String())
	}
	s := out.String()
	for _, want := range []string{"alpha", "beta", "action", "damage", "result:"} {
		if !strings.Contains(s, want) {
			t.Errorf("fight output missing %q, got:\n%s", want, s)
		}
	}
	if !strings.Contains(s, "wins") && !strings.Contains(s, "draw") {
		t.Errorf("result line names neither a winner nor a draw, got:\n%s", s)
	}
}

func TestBenchDeterministic(t *testing.T) {
	args := []string{"--cards", "testdata/cards", "bench", "alpha", "beta", "-n", "40"}
	var first, second bytes.Buffer
	if code := run(args, &first); code != 0 {
		t.Fatalf("first bench exited %d, output:\n%s", code, first.String())
	}
	if code := run(args, &second); code != 0 {
		t.Fatalf("second bench exited %d, output:\n%s", code, second.String())
	}
	if first.String() != second.String() {
		t.Errorf("two identical bench runs differ\nfirst:\n%s\nsecond:\n%s", first.String(), second.String())
	}
}

func TestCheckExitCode(t *testing.T) {
	if code := run([]string{"--cards", "testdata/broken", "check"}, io.Discard); code != 1 {
		t.Errorf("check with a broken card exited %d, want 1", code)
	}
	if code := run([]string{"--cards", "testdata/cards", "check"}, io.Discard); code != 0 {
		t.Errorf("check with valid cards exited %d, want 0", code)
	}
}

func TestUnknownCardErrors(t *testing.T) {
	if code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "nope"}, io.Discard); code == 0 {
		t.Errorf("fight with an unknown card exited 0, want nonzero")
	}
	if code := run([]string{"--cards", "testdata/cards", "bench", "nope", "beta"}, io.Discard); code == 0 {
		t.Errorf("bench with an unknown card exited 0, want nonzero")
	}
}

// clashCard has one attack per clash type with different powers.
func clashCard(id string) *cards.Card {
	return &cards.Card{ID: id, Type: cards.CardTypeCharacter, Attacks: []cards.Attack{
		{ID: id + "_melee", Name: "Slash", Kind: cards.SkillMelee, Power: 60, Speed: 10},
		{ID: id + "_dash", Name: "Dash", Kind: cards.SkillDash, Power: 30, Speed: 10},
		{ID: id + "_ranged", Name: "Shot", Kind: cards.SkillRanged, Power: 20, Speed: 10},
	}}
}

func TestClashPolicyCountersLastType(t *testing.T) {
	a, b := clashCard("a"), clashCard("b")
	fa := duel.Fighter{Card: a, Stats: cards.Stats{Health: 500, Aura: 100, Damage: 100, Speed: 5}}
	fb := duel.Fighter{Card: b, Stats: fa.Stats}
	rules := duel.DefaultRules()
	f, err := duel.New(fa, fb, 1, rules)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := newPolicy("clash", a, b, rules)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(1, 1))

	// No history yet: greedy, the strongest attack.
	if got := policy(f, duel.SideA, rng); got.Attack != "a_melee" {
		t.Errorf("first pick = %q, want a_melee (greedy)", got.Attack)
	}
	// The opponent plays ranged twice: counter with the attack that beats ranged.
	for i := 0; i < 2; i++ {
		if _, err := f.Resolve(duel.Choice{Attack: "a_melee"}, duel.Choice{Attack: "b_ranged"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := policy(f, duel.SideA, rng); got.Attack != "a_dash" {
		t.Errorf("pick against [ranged ranged] = %q, want a_dash", got.Attack)
	}
}

func TestPredictClashTieGoesToLatest(t *testing.T) {
	card := clashCard("b")
	got, ok := predictClash([]duel.Choice{{Attack: "b_dash"}, {Attack: "b_ranged"}}, card)
	if !ok || got != "ranged" {
		t.Errorf("predict = %q, %v, want ranged", got, ok)
	}
	got, _ = predictClash([]duel.Choice{{Attack: "b_dash"}, {Attack: "b_ranged"}, {Attack: "b_ranged"}}, card)
	if got != "ranged" {
		t.Errorf("predict = %q, want ranged", got)
	}
	if _, ok := predictClash(nil, card); ok {
		t.Error("empty history gave a prediction")
	}
}

func TestMatrixFlags(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"--cards", "testdata/cards", "matrix", "-n", "6", "--policy", "clash", "--no-clash", "--clash-bonus", "10"}, &out); code != 0 {
		t.Fatalf("matrix --no-clash exited %d:\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "types 0") {
		t.Errorf("--no-clash left clash types in the rules:\n%s", out.String())
	}
	out.Reset()
	if code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "beta", "--no-clash"}, &out); code != 0 {
		t.Fatalf("fight --no-clash exited %d:\n%s", code, out.String())
	}
	if strings.Contains(out.String(), "clash") {
		t.Errorf("--no-clash fight still printed a clash event:\n%s", out.String())
	}

	// Positive control: gamma's ranged attack beats alpha's melee ones, so the
	// same fight with the default rules does print a clash event.
	out.Reset()
	if code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "gamma"}, &out); code != 0 {
		t.Fatalf("fight alpha gamma exited %d:\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "clash") {
		t.Errorf("default fight printed no clash event:\n%s", out.String())
	}
	out.Reset()
	if code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "gamma", "--no-clash"}, &out); code != 0 {
		t.Fatalf("fight --no-clash exited %d:\n%s", code, out.String())
	}
	if strings.Contains(out.String(), "clash") {
		t.Errorf("--no-clash fight alpha gamma still printed a clash event:\n%s", out.String())
	}
}

func TestFirstStrikeFlag(t *testing.T) {
	for _, flags := range [][]string{{}, {"--first-strike"}, {"--first-strike=false"}} {
		var out bytes.Buffer
		args := append([]string{"--cards", "testdata/cards", "bench", "alpha", "beta", "-n", "6", "--policy", "mixed"}, flags...)
		if code := run(args, &out); code != 0 {
			t.Fatalf("bench %v exited %d:\n%s", flags, code, out.String())
		}
	}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, duel.DefaultRules().Clash.FirstStrike},
		{[]string{"--first-strike"}, true},
		{[]string{"--first-strike=false"}, false},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		cf := addClashFlags(fs)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		got := cf.rules().Clash
		if got.FirstStrike != tc.want || got.BonusPct != duel.DefaultRules().Clash.BonusPct {
			t.Errorf("%v gave %+v, want first strike %v", tc.args, got, tc.want)
		}
	}
}
