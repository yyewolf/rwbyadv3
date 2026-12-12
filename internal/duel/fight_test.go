package duel

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// testRules is the ruleset every test uses unless it is about dodge or regen.
func testRules() Rules {
	return Rules{DodgeBase: 0, DodgeCap: 0, TurnCap: 50, AuraRegenPct: 0}
}

func mkStats(health, aura, armor, damage, healing, speed int) cards.Stats {
	return cards.Stats{
		Health:  health,
		Aura:    aura,
		Armor:   armor,
		Damage:  damage,
		Healing: healing,
		Speed:   speed,
	}
}

// mkFighter builds a fighter whose card carries the same stats it fights with.
func mkFighter(id string, stats cards.Stats, attacks ...cards.Attack) Fighter {
	card := &cards.Card{ID: id, Name: strings.ToUpper(id[:1]) + id[1:], BaseStats: stats, Attacks: attacks}
	return NewFighter(card, stats)
}

// idleAttack is a free attack that does nothing, for the passive side of a test.
func idleAttack() cards.Attack {
	return cards.Attack{ID: "idle", Name: "Idle", Power: 0, Speed: 0}
}

func newFight(t *testing.T, a, b Fighter, seed uint64, rules Rules) *Fight {
	t.Helper()
	f, err := New(a, b, seed, rules)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return f
}

func eventsOfKind(events []Event, kind EventKind) []Event {
	var out []Event
	for _, ev := range events {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

func assertDamageEvent(t *testing.T, events []Event, wantAmount, wantAura, wantHealth int) Event {
	t.Helper()
	damages := eventsOfKind(events, EventDamage)
	if len(damages) != 1 {
		t.Fatalf("expected exactly 1 damage event, got %d in %+v", len(damages), events)
	}
	got := damages[0]
	if got.Amount != wantAmount || got.AuraDamage != wantAura || got.HealthDamage != wantHealth {
		t.Fatalf("damage event = %+v, want Amount %d, AuraDamage %d, HealthDamage %d", got, wantAmount, wantAura, wantHealth)
	}
	return got
}

func TestDamageFormula(t *testing.T) {
	a := mkFighter("attacker", mkStats(100, 100, 0, 50, 0, 10),
		cards.Attack{ID: "hit", Name: "Hit", Power: 80, Speed: 10})
	b := mkFighter("defender", mkStats(100, 0, 25, 10, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "hit"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	assertDamageEvent(t, events, 32, 0, 32)
	view := f.Snapshot(1)
	if view.Health != 68 {
		t.Fatalf("defender health = %d, want 68", view.Health)
	}
}

func TestAuraAbsorbsFirst(t *testing.T) {
	a := mkFighter("attacker", mkStats(100, 100, 0, 50, 0, 10),
		cards.Attack{ID: "hit", Name: "Hit", Power: 80, Speed: 10})
	b := mkFighter("defender", mkStats(100, 20, 25, 10, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "hit"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	assertDamageEvent(t, events, 32, 20, 12)
	view := f.Snapshot(1)
	if view.Aura != 0 {
		t.Fatalf("defender aura = %d, want 0", view.Aura)
	}
	if view.Health != 88 {
		t.Fatalf("defender health = %d, want 88", view.Health)
	}
}

func TestTurnOrderBySpeed(t *testing.T) {
	cases := []struct {
		name      string
		aSpeed    int
		bSpeed    int
		aAttack   int
		bAttack   int
		wantFirst Side
	}{
		{"fast attack on side 0", 0, 0, 30, 10, 0},
		{"fast attack on side 1", 0, 0, 10, 30, 1},
		{"fighter speed adds to priority", 20, 0, 10, 25, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, tc.aSpeed),
				cards.Attack{ID: "a", Power: 0, Speed: tc.aAttack})
			b := mkFighter("beta", mkStats(100, 100, 0, 10, 0, tc.bSpeed),
				cards.Attack{ID: "b", Power: 0, Speed: tc.bAttack})
			f := newFight(t, a, b, 1, testRules())

			events, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "b"})
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}

			actions := eventsOfKind(events, EventAction)
			if len(actions) != 2 {
				t.Fatalf("expected 2 action events, got %+v", events)
			}
			if actions[0].Actor != tc.wantFirst {
				t.Fatalf("first actor = %d, want %d", actions[0].Actor, tc.wantFirst)
			}
		})
	}
}

func TestDodgeChance(t *testing.T) {
	rules := Rules{DodgeBase: 30, DodgePerSpeed: 0, DodgeCap: 30, TurnCap: 1000, AuraRegenPct: 0}
	a := mkFighter("attacker", mkStats(1_000_000, 1_000_000, 0, 100, 0, 5),
		cards.Attack{ID: "hit", Name: "Hit", Power: 100, Speed: 10})
	b := mkFighter("target", mkStats(1_000_000, 1_000_000, 0, 0, 0, 5), idleAttack())
	f := newFight(t, a, b, 42, rules)

	dodges := 0
	for turn := 0; turn < 1000; turn++ {
		events, err := f.Resolve(Choice{Attack: "hit"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("turn %d: Resolve: %v", turn+1, err)
		}
		for _, ev := range events {
			if ev.Kind == EventDodge && ev.Actor == 1 {
				dodges++
			}
		}
	}

	if dodges < 250 || dodges > 350 {
		t.Fatalf("dodges over 1000 hits = %d, want between 250 and 350", dodges)
	}
}

func TestStunSkipsNextAction(t *testing.T) {
	a := mkFighter("stunner", mkStats(100, 100, 0, 100, 0, 30),
		cards.Attack{ID: "zap", Name: "Zap", Power: 10, Speed: 10, Stun: 100})
	b := mkFighter("victim", mkStats(100, 0, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "zap"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	stunned := eventsOfKind(events, EventStunned)
	if len(stunned) != 1 {
		t.Fatalf("expected exactly 1 stunned event, got %+v", events)
	}
	if stunned[0].Actor != 1 || stunned[0].Turn != 1 {
		t.Fatalf("stunned event = %+v, want Actor 1 on turn 1", stunned[0])
	}
	for _, ev := range events {
		if ev.Kind == EventAction && ev.Actor == 1 {
			t.Fatalf("stunned fighter acted anyway: %+v", events)
		}
	}
	if view := f.Snapshot(1); view.Health != 90 {
		t.Fatalf("victim health = %d, want 90", view.Health)
	}
}

func TestNoDoubleStun(t *testing.T) {
	a := mkFighter("stunner", mkStats(100, 100, 0, 100, 0, 30),
		cards.Attack{ID: "zap", Name: "Zap", Power: 10, Speed: 10, Stun: 100})
	b := mkFighter("victim", mkStats(100, 0, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	if _, err := f.Resolve(Choice{Attack: "zap"}, Choice{Attack: "idle"}); err != nil {
		t.Fatalf("turn 1: Resolve: %v", err)
	}
	events, err := f.Resolve(Choice{Attack: "zap"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("turn 2: Resolve: %v", err)
	}

	stunned := eventsOfKind(events, EventStunned)
	if len(stunned) != 0 {
		t.Fatalf("second stun was not ignored: %+v", events)
	}
	acted := false
	for _, ev := range events {
		if ev.Kind == EventAction && ev.Actor == 1 {
			acted = true
		}
	}
	if !acted {
		t.Fatalf("victim did not act on turn 2: %+v", events)
	}
	if view := f.Snapshot(1); view.Health != 80 {
		t.Fatalf("victim health = %d, want 80", view.Health)
	}
}

func TestCooldownAndAuraCostLimitChoices(t *testing.T) {
	t.Run("aura cost", func(t *testing.T) {
		a := mkFighter("poor", mkStats(100, 100, 0, 10, 0, 0),
			cards.Attack{ID: "free", Power: 0},
			cards.Attack{ID: "big", Power: 50, AuraCost: 200})
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		choices := f.Choices(0)
		if len(choices) != 1 || choices[0].Attack != "free" {
			t.Fatalf("choices = %+v, want only the free attack", choices)
		}
	})

	t.Run("cooldown", func(t *testing.T) {
		a := mkFighter("cooldown", mkStats(100, 100, 0, 0, 0, 0),
			cards.Attack{ID: "free", Power: 0},
			cards.Attack{ID: "cd", Power: 0, Cooldown: 2})
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		has := func(ss []Choice, id string) bool {
			for _, c := range ss {
				if c.Attack == id {
					return true
				}
			}
			return false
		}

		if !has(f.Choices(0), "cd") {
			t.Fatalf("turn 1: cd missing from choices: %+v", f.Choices(0))
		}
		if _, err := f.Resolve(Choice{Attack: "cd"}, Choice{Attack: "idle"}); err != nil {
			t.Fatalf("turn 1: Resolve: %v", err)
		}
		if _, err := f.Resolve(Choice{Attack: "free"}, Choice{Attack: "idle"}); err != nil {
			t.Fatalf("turn 2: Resolve: %v", err)
		}
		if choices := f.Choices(0); has(choices, "cd") {
			t.Fatalf("turn 3: cd should still be on cooldown: %+v", choices)
		}
		if _, err := f.Resolve(Choice{Attack: "free"}, Choice{Attack: "idle"}); err != nil {
			t.Fatalf("turn 3: Resolve: %v", err)
		}
		if choices := f.Choices(0); !has(choices, "cd") {
			t.Fatalf("turn 4: cd should be back: %+v", choices)
		}
	})

	t.Run("semblance affordable", func(t *testing.T) {
		a := mkFighter(" semblance", mkStats(100, 100, 0, 0, 0, 0),
			cards.Attack{ID: "free", Power: 0})
		a.Card.Semblance = &cards.Semblance{Name: "Burst", AuraCost: 50}
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		choices := f.Choices(0)
		if len(choices) != 2 || !choices[1].Semblance {
			t.Fatalf("choices = %+v, want the semblance last", choices)
		}

		events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		var semblanceAction *Event
		acted := 0
		for i := range events {
			if events[i].Kind == EventAction {
				acted++
				if events[i].Actor == 0 {
					semblanceAction = &events[i]
				}
			}
		}
		if acted != 2 {
			t.Fatalf("expected both sides to act: %+v", events)
		}
		if semblanceAction == nil || semblanceAction.Attack != "semblance" || semblanceAction.Source != "semblance" {
			t.Fatalf("semblance action event missing: %+v", events)
		}
		if view := f.Snapshot(0); view.Aura != 50 {
			t.Fatalf("aura after semblance = %d, want 50 (cost paid)", view.Aura)
		}
	})

	t.Run("semblance too expensive", func(t *testing.T) {
		a := mkFighter("broke", mkStats(100, 30, 0, 0, 0, 0),
			cards.Attack{ID: "free", Power: 0})
		a.Card.Semblance = &cards.Semblance{Name: "Burst", AuraCost: 50}
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		choices := f.Choices(0)
		if len(choices) != 1 || choices[0].Semblance {
			t.Fatalf("choices = %+v, want only the free attack", choices)
		}
	})
}

func TestChoicesNeverEmpty(t *testing.T) {
	a := mkFighter("broke", mkStats(100, 0, 0, 10, 0, 0),
		cards.Attack{ID: "costly", Power: 50, AuraCost: 10},
		cards.Attack{ID: "free", Power: 0})
	b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	choices := f.Choices(0)
	if len(choices) == 0 {
		t.Fatal("choices are empty with 0 aura")
	}
	if len(choices) != 1 || choices[0].Attack != "free" {
		t.Fatalf("choices = %+v, want only the free attack", choices)
	}

	if _, err := f.Resolve(Choice{Attack: "free"}, Choice{Attack: "idle"}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if choices := f.Choices(0); len(choices) == 0 {
		t.Fatal("choices are empty after a turn")
	}
}

func TestKnockoutEndsFight(t *testing.T) {
	a := mkFighter("killer", mkStats(100, 100, 0, 100, 0, 30),
		cards.Attack{ID: "smite", Name: "Smite", Power: 100, Speed: 10})
	b := mkFighter("victim", mkStats(10, 0, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "smite"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(eventsOfKind(events, EventKnockout)) != 1 {
		t.Fatalf("missing knockout event: %+v", events)
	}
	if len(eventsOfKind(events, EventEnd)) != 1 {
		t.Fatalf("missing end event: %+v", events)
	}
	for _, ev := range events {
		if ev.Kind == EventAction && ev.Actor == 1 {
			t.Fatalf("dead fighter acted: %+v", events)
		}
	}

	result, ok := f.Result()
	if !ok {
		t.Fatal("fight should be over")
	}
	if result.Winner != 0 || result.Reason != EndKnockout || result.Turns != 1 {
		t.Fatalf("result = %+v, want winner 0, EndKnockout, 1 turn", result)
	}

	if _, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"}); err == nil {
		t.Fatal("Resolve after the end should fail")
	}
}

func TestTurnCapHealthShare(t *testing.T) {
	t.Run("higher health share wins", func(t *testing.T) {
		rules := Rules{DodgeBase: 0, DodgeCap: 0, TurnCap: 3, AuraRegenPct: 0}
		a := mkFighter("chipper", mkStats(100, 100, 0, 100, 0, 30),
			cards.Attack{ID: "chip", Power: 10, Speed: 10})
		b := mkFighter("tanky", mkStats(100, 0, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, rules)

		for turn := 0; turn < 3; turn++ {
			if _, err := f.Resolve(Choice{Attack: "chip"}, Choice{Attack: "idle"}); err != nil {
				t.Fatalf("turn %d: Resolve: %v", turn+1, err)
			}
		}

		result, ok := f.Result()
		if !ok {
			t.Fatal("fight should be over at the turn cap")
		}
		if result.Winner != 0 || result.Reason != EndTurnCap || result.Turns != 3 {
			t.Fatalf("result = %+v, want winner 0, EndTurnCap, 3 turns", result)
		}
	})

	t.Run("equal shares draw", func(t *testing.T) {
		rules := Rules{DodgeBase: 0, DodgeCap: 0, TurnCap: 3, AuraRegenPct: 0}
		a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, 30),
			cards.Attack{ID: "a", Power: 0, Speed: 10})
		b := mkFighter("beta", mkStats(100, 100, 0, 10, 0, 0),
			cards.Attack{ID: "b", Power: 0, Speed: 10})
		f := newFight(t, a, b, 1, rules)

		for turn := 0; turn < 3; turn++ {
			if _, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "b"}); err != nil {
				t.Fatalf("turn %d: Resolve: %v", turn+1, err)
			}
		}

		result, ok := f.Result()
		if !ok {
			t.Fatal("fight should be over at the turn cap")
		}
		if result.Winner != -1 || result.Reason != EndTurnCap {
			t.Fatalf("result = %+v, want a draw by turn cap", result)
		}
	})
}

func TestDoubleKnockoutIsDraw(t *testing.T) {
	a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, 10),
		cards.Attack{ID: "smash", Name: "Smash", Power: 50, Speed: 10})
	b := mkFighter("beta", mkStats(100, 100, 0, 10, 0, 10),
		cards.Attack{ID: "smash", Name: "Smash", Power: 50, Speed: 10})
	f := newFight(t, a, b, 1, testRules())

	// A scripted recoil or a shared damage effect (later tasks) can drop both
	// fighters during the same action. Set both healths to 0 directly and run
	// the internal end-of-action check.
	f.fighters[0].health = 0
	f.fighters[1].health = 0
	f.checkKnockout()

	knockouts := eventsOfKind(f.pending, EventKnockout)
	if len(knockouts) != 2 {
		t.Fatalf("expected 2 knockout events, one per fallen fighter, got %+v", f.pending)
	}
	fallen := map[Side]bool{}
	for _, ev := range knockouts {
		fallen[ev.Target] = true
	}
	if !fallen[0] || !fallen[1] {
		t.Fatalf("knockout events must cover both fallen fighters: %+v", knockouts)
	}
	if len(eventsOfKind(f.pending, EventEnd)) != 1 {
		t.Fatalf("missing end event: %+v", f.pending)
	}

	result, ok := f.Result()
	if !ok {
		t.Fatal("fight should be over")
	}
	if result.Winner != -1 || result.Reason != EndKnockout {
		t.Fatalf("result = %+v, want a draw by knockout", result)
	}
}

func TestKnockoutSideZeroFalls(t *testing.T) {
	a := mkFighter("victim", mkStats(10, 0, 0, 0, 0, 0), idleAttack())
	b := mkFighter("killer", mkStats(100, 100, 0, 100, 0, 30),
		cards.Attack{ID: "smite", Name: "Smite", Power: 100, Speed: 10})
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "smite"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	knockouts := eventsOfKind(events, EventKnockout)
	if len(knockouts) != 1 || knockouts[0].Target != 0 || knockouts[0].Actor != 1 {
		t.Fatalf("knockout events = %+v, want one event with side 0 fallen", knockouts)
	}

	result, ok := f.Result()
	if !ok {
		t.Fatal("fight should be over")
	}
	if result.Winner != 1 || result.Reason != EndKnockout {
		t.Fatalf("result = %+v, want winner 1 by knockout", result)
	}
}

func TestAuraDrainedFallbackIsLogged(t *testing.T) {
	drainer := mkFighter("drainer", mkStats(1000, 1000, 0, 100, 0, 30),
		cards.Attack{ID: "drain", Name: "Drain", Power: 100, Speed: 10})

	assertSwap := func(t *testing.T, events []Event, wantOriginal, wantFallback string) {
		t.Helper()
		logs := eventsOfKind(events, EventLog)
		if len(logs) != 1 {
			t.Fatalf("expected 1 log event, got %+v", events)
		}
		want := fmt.Sprintf("not enough aura for %s, used %s instead", wantOriginal, wantFallback)
		if logs[0].Actor != 0 || logs[0].Attack != wantOriginal || logs[0].Text != want {
			t.Fatalf("log event = %+v, want Actor 0, Attack %q, Text %q", logs[0], wantOriginal, want)
		}

		var swap *Event
		for i := range events {
			if events[i].Kind == EventLog {
				swap = &events[i]
			}
			if events[i].Kind == EventAction && events[i].Actor == 0 {
				if events[i].Attack != wantFallback {
					t.Fatalf("side 0 action = %+v, want the fallback attack %q", events[i], wantFallback)
				}
				if swap == nil {
					t.Fatalf("log event must come before the fallback action: %+v", events)
				}
				break
			}
		}
	}

	t.Run("attack", func(t *testing.T) {
		a := mkFighter("victim", mkStats(1000, 50, 0, 10, 0, 0),
			cards.Attack{ID: "big", Name: "Big", Power: 50, AuraCost: 50, Speed: 0},
			cards.Attack{ID: "free", Name: "Free", Power: 0, Speed: 0})
		f := newFight(t, a, drainer, 1, testRules())

		// "big" is affordable when the turn is validated, but the drainer acts
		// first and strips side 0's aura, so the engine falls back to "free".
		events, err := f.Resolve(Choice{Attack: "big"}, Choice{Attack: "drain"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		assertSwap(t, events, "big", "free")
		if view := f.Snapshot(0); view.Aura != 0 {
			t.Fatalf("aura = %d, want 0 (fallback attack is free)", view.Aura)
		}
	})

	t.Run("semblance", func(t *testing.T) {
		a := mkFighter("victim", mkStats(1000, 50, 0, 10, 0, 0),
			cards.Attack{ID: "free", Name: "Free", Power: 0, Speed: 0})
		a.Card.Semblance = &cards.Semblance{Name: "Burst", AuraCost: 50}
		f := newFight(t, a, drainer, 1, testRules())

		// The semblance is affordable when the turn is validated, but the
		// drained aura must not let it run for free.
		events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "drain"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		assertSwap(t, events, "semblance", "free")
		if view := f.Snapshot(0); view.Aura != 0 {
			t.Fatalf("aura = %d, want 0 (semblance not used)", view.Aura)
		}
		for _, ev := range events {
			if ev.Kind == EventAura && ev.Actor == 0 && ev.Amount < 0 {
				t.Fatalf("side 0 paid an aura cost after the swap: %+v", events)
			}
		}
	})
}

func TestResolveRejectsIllegal(t *testing.T) {
	t.Run("unknown attack", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, 0), cards.Attack{ID: "free", Power: 0})
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		before := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if _, err := f.Resolve(Choice{Attack: "nope"}, Choice{Attack: "idle"}); err == nil {
			t.Fatal("unknown attack id should be rejected")
		}
		after := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("snapshot changed on rejected resolve: %+v -> %+v", before, after)
		}
	})

	t.Run("attack on cooldown", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, 0),
			cards.Attack{ID: "free", Power: 0},
			cards.Attack{ID: "cd", Power: 0, Cooldown: 2})
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		if _, err := f.Resolve(Choice{Attack: "cd"}, Choice{Attack: "idle"}); err != nil {
			t.Fatalf("turn 1: Resolve: %v", err)
		}
		before := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if _, err := f.Resolve(Choice{Attack: "cd"}, Choice{Attack: "idle"}); err == nil {
			t.Fatal("attack on cooldown should be rejected")
		}
		after := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("snapshot changed on rejected resolve: %+v -> %+v", before, after)
		}
	})

	t.Run("not enough aura", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(100, 100, 0, 10, 0, 0),
			cards.Attack{ID: "free", Power: 0},
			cards.Attack{ID: "big", Power: 50, AuraCost: 1000})
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		before := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if _, err := f.Resolve(Choice{Attack: "big"}, Choice{Attack: "idle"}); err == nil {
			t.Fatal("unaffordable attack should be rejected")
		}
		after := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("snapshot changed on rejected resolve: %+v -> %+v", before, after)
		}
	})

	t.Run("after the end", func(t *testing.T) {
		a := mkFighter("killer", mkStats(100, 100, 0, 100, 0, 30),
			cards.Attack{ID: "smite", Power: 100, Speed: 10})
		b := mkFighter("victim", mkStats(10, 0, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		if _, err := f.Resolve(Choice{Attack: "smite"}, Choice{Attack: "idle"}); err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		before := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if _, err := f.Resolve(Choice{Attack: "smite"}, Choice{Attack: "idle"}); err == nil {
			t.Fatal("Resolve after the end should fail")
		}
		after := [2]FighterView{f.Snapshot(0), f.Snapshot(1)}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("snapshot changed on rejected resolve: %+v -> %+v", before, after)
		}
	})
}

func TestReplay(t *testing.T) {
	rules := Rules{DodgeBase: 10, DodgePerSpeed: 2, DodgeCap: 30, TurnCap: 50, AuraRegenPct: 5}
	build := func() *Fight {
		a := mkFighter("alpha", mkStats(5000, 1000, 10, 60, 5, 8),
			cards.Attack{ID: "quick", Power: 30, Speed: 25, Stun: 40},
			cards.Attack{ID: "rest", Power: 0, Speed: 5, AuraGain: 30, Heal: 20},
			cards.Attack{ID: "heavy", Power: 70, Speed: 10, AuraCost: 20, Cooldown: 3})
		b := mkFighter("beta", mkStats(5000, 1000, 20, 55, 0, 12),
			cards.Attack{ID: "jab", Power: 40, Speed: 15, Stun: 25},
			cards.Attack{ID: "guard", Power: 0, Speed: 20, AuraGain: 10})
		return newFight(t, a, b, 123, rules)
	}

	aChoices := make([]Choice, 20)
	bChoices := make([]Choice, 20)
	for i := 0; i < 20; i++ {
		switch i % 4 {
		case 0, 3:
			aChoices[i] = Choice{Attack: "quick"}
		case 1:
			aChoices[i] = Choice{Attack: "rest"}
		case 2:
			aChoices[i] = Choice{Attack: "heavy"}
		}
		if i%2 == 0 {
			bChoices[i] = Choice{Attack: "jab"}
		} else {
			bChoices[i] = Choice{Attack: "guard"}
		}
	}

	play := func(f *Fight) []Event {
		var all []Event
		for turn := 0; turn < 20; turn++ {
			events, err := f.Resolve(aChoices[turn], bChoices[turn])
			if err != nil {
				t.Fatalf("turn %d: Resolve: %v", turn+1, err)
			}
			all = append(all, events...)
		}
		return all
	}

	fight1 := build()
	events1 := play(fight1)
	fight2 := build()
	events2 := play(fight2)

	if len(events1) == 0 {
		t.Fatal("no events recorded")
	}
	if _, ended := fight1.Result(); ended {
		t.Fatal("fight 1 should still be running after 20 turns")
	}
	if _, ended := fight2.Result(); ended {
		t.Fatal("fight 2 should still be running after 20 turns")
	}
	if !reflect.DeepEqual(events1, events2) {
		t.Fatal("same seed and choices produced different events")
	}

	// Both fights end the same way at the turn cap.
	for {
		_, done1 := fight1.Result()
		_, done2 := fight2.Result()
		if done1 != done2 {
			t.Fatal("fights ended on different turns")
		}
		if done1 {
			break
		}
		if _, err := fight1.Resolve(Choice{Attack: "quick"}, Choice{Attack: "jab"}); err != nil {
			t.Fatalf("tail: Resolve: %v", err)
		}
		if _, err := fight2.Resolve(Choice{Attack: "quick"}, Choice{Attack: "jab"}); err != nil {
			t.Fatalf("tail: Resolve: %v", err)
		}
	}
	result1, ok1 := fight1.Result()
	result2, ok2 := fight2.Result()
	if !ok1 || !ok2 {
		t.Fatal("fights should be over at the turn cap")
	}
	if result1 != result2 {
		t.Fatalf("results differ: %+v vs %+v", result1, result2)
	}
}
