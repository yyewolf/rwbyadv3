package duel

import (
	"reflect"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// lookupStatus returns the first active status with this name and stat.
func lookupStatus(f *Fight, s Side, name, stat string) (StatusView, bool) {
	for _, v := range f.Snapshot(s).Statuses {
		if v.Name == name && v.Stat == stat {
			return v, true
		}
	}
	return StatusView{}, false
}

// findStatus requires the status to be present.
func findStatus(t *testing.T, f *Fight, s Side, name, stat string) StatusView {
	t.Helper()
	v, ok := lookupStatus(f, s, name, stat)
	if !ok {
		t.Fatalf("status %q (stat %q) missing: %+v", name, stat, f.Snapshot(s).Statuses)
	}
	return v
}

func TestBurnTicksAtTurnStart(t *testing.T) {
	// Armor 50 and aura 4 prove burn ignores armor and burns Aura first:
	// 10 burn damage splits into 4 Aura + 6 Health, not 10 * 100 / 150.
	a := mkFighter("burned", mkStats(100, 4, 50, 10, 0, 0), idleAttack())
	b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	f.applyStatus(0, "burn", 10, 2)

	events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	burns := 0
	for _, ev := range events {
		if ev.Kind != EventDamage {
			continue
		}
		if ev.Source != "burn" || ev.Target != 0 {
			t.Fatalf("unexpected damage event: %+v", ev)
		}
		burns++
		if ev.Amount != 10 || ev.AuraDamage != 4 || ev.HealthDamage != 6 {
			t.Fatalf("burn damage = %+v, want Amount 10, Aura 4, Health 6", ev)
		}
	}
	if burns != 1 {
		t.Fatalf("expected exactly 1 burn tick at turn start, got %d in %+v", burns, events)
	}
}

func TestBleedTicksOnAction(t *testing.T) {
	t.Run("ticks when the fighter acts", func(t *testing.T) {
		// Armor 25 proves bleed goes through the armor step: 10 bleed -> 8.
		a := mkFighter("bleeder", mkStats(100, 0, 25, 10, 0, 0), idleAttack())
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		f.applyStatus(0, "bleed", 10, 2)

		events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		bleeds := 0
		for _, ev := range events {
			if ev.Kind != EventDamage {
				continue
			}
			if ev.Source != "bleed" || ev.Target != 0 {
				t.Fatalf("unexpected damage event: %+v", ev)
			}
			bleeds++
			if ev.Amount != 8 || ev.AuraDamage != 0 || ev.HealthDamage != 8 {
				t.Fatalf("bleed damage = %+v, want Amount 8 after armor", ev)
			}
		}
		if bleeds != 1 {
			t.Fatalf("expected exactly 1 bleed tick, got %d in %+v", bleeds, events)
		}
	})

	t.Run("ticks even when stunned", func(t *testing.T) {
		a := mkFighter("bleeder", mkStats(100, 0, 0, 10, 0, 0), idleAttack())
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		f.applyStatus(0, "bleed", 6, 2)
		f.applyStatus(0, "stun", 100, 5)

		events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		var bleed, stunned bool
		for _, ev := range events {
			if ev.Kind == EventDamage && ev.Source == "bleed" && ev.Target == 0 {
				bleed = true
			}
			if ev.Kind == EventStunned && ev.Actor == 0 {
				stunned = true
			}
			if ev.Kind == EventAction && ev.Actor == 0 {
				t.Fatalf("stunned fighter acted anyway: %+v", events)
			}
		}
		if !bleed {
			t.Fatalf("bleed did not tick on a stunned fighter: %+v", events)
		}
		if !stunned {
			t.Fatalf("stunned event missing: %+v", events)
		}
		if view := f.Snapshot(0); view.Health != 94 {
			t.Fatalf("bleeder health = %d, want 94 (only the bleed tick)", view.Health)
		}
	})
}

func TestGuardReducesAfterArmor(t *testing.T) {
	a := mkFighter("attacker", mkStats(100, 100, 0, 50, 0, 10),
		cards.Attack{ID: "hit", Name: "Hit", Power: 80, Speed: 10})
	b := mkFighter("defender", mkStats(100, 0, 25, 10, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	// 80 power * 50% damage = 40 raw, armor 25 -> 32, guard 50 -> 16.
	f.applyStatus(1, "guard", 50, 2)

	events, err := f.Resolve(Choice{Attack: "hit"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	got := assertDamageEvent(t, events, 16, 0, 16)
	if got.Source != "attack" {
		t.Fatalf("damage source = %q, want attack", got.Source)
	}
	if view := f.Snapshot(1); view.Health != 84 {
		t.Fatalf("defender health = %d, want 84", view.Health)
	}
}

func TestBuffDebuffChangeEffectiveStat(t *testing.T) {
	a := mkFighter("alpha", mkStats(100, 100, 20, 40, 10, 5),
		cards.Attack{ID: "shout", Name: "Shout", Power: 0, Speed: 0, Effects: []cards.Effect{
			{Status: "buff", Target: "self", Stat: "damage", Strength: 50, Turns: 3},
			{Status: "debuff", Target: "foe", Stat: "armor", Strength: 50, Turns: 3},
		}})
	b := mkFighter("beta", mkStats(100, 100, 20, 40, 10, 5), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	events, err := f.Resolve(Choice{Attack: "shout"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if statuses := eventsOfKind(events, EventStatus); len(statuses) != 2 {
		t.Fatalf("expected 2 status events, got %+v", events)
	}

	va := f.Snapshot(0)
	if va.Stats.Damage != 60 {
		t.Fatalf("buffed damage = %d, want 60", va.Stats.Damage)
	}
	if va.Stats.Armor != 20 || va.Stats.Speed != 5 || va.Stats.Healing != 10 || va.Stats.Health != 100 {
		t.Fatalf("buff changed unrelated stats: %+v", va.Stats)
	}
	// The application turn counts: the buff was applied on turn 1, so its
	// duration is 2 after turn 1's end.
	if want := []StatusView{{Name: "buff", Strength: 50, Turns: 2, Stat: "damage"}}; !reflect.DeepEqual(va.Statuses, want) {
		t.Fatalf("statuses = %+v, want %+v", va.Statuses, want)
	}

	vb := f.Snapshot(1)
	if vb.Stats.Armor != 10 {
		t.Fatalf("debuffed armor = %d, want 10", vb.Stats.Armor)
	}
	if vb.Stats.Damage != 40 {
		t.Fatalf("debuff changed unrelated stats: %+v", vb.Stats)
	}
	if want := []StatusView{{Name: "debuff", Strength: 50, Turns: 2, Stat: "armor"}}; !reflect.DeepEqual(vb.Statuses, want) {
		t.Fatalf("statuses = %+v, want %+v", vb.Statuses, want)
	}
}

func TestReapplyKeepsStronger(t *testing.T) {
	t.Run("burn", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(100, 0, 0, 10, 0, 0), idleAttack())
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		f.applyStatus(0, "burn", 5, 3)
		f.applyStatus(0, "burn", 10, 2) // stronger strength, shorter duration

		st := findStatus(t, f, 0, "burn", "")
		if st.Strength != 10 || st.Turns != 3 {
			t.Fatalf("reapplied burn = %+v, want Strength 10, Turns 3", st)
		}

		f.applyStatus(0, "burn", 4, 1) // weaker on both axes

		st = findStatus(t, f, 0, "burn", "")
		if st.Strength != 10 || st.Turns != 3 {
			t.Fatalf("weaker reapply changed the status: %+v, want Strength 10, Turns 3", st)
		}
		if got := f.Snapshot(0).Statuses; len(got) != 1 {
			t.Fatalf("reapplying stacked duplicates: %+v", got)
		}
	})

	t.Run("buff tracked per stat", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(100, 100, 0, 40, 0, 5), idleAttack())
		b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		f.applyStatusFull(0, "buff", "damage", 20, 2)
		f.applyStatusFull(0, "buff", "damage", 40, 5)

		st := findStatus(t, f, 0, "buff", "damage")
		if st.Strength != 40 || st.Turns != 5 {
			t.Fatalf("reapplied buff = %+v, want Strength 40, Turns 5", st)
		}

		f.applyStatusFull(0, "buff", "speed", 10, 4)
		if st := findStatus(t, f, 0, "buff", "speed"); st.Strength != 10 || st.Turns != 4 {
			t.Fatalf("speed buff = %+v, want Strength 10, Turns 4", st)
		}
		if got := f.Snapshot(0).Statuses; len(got) != 2 {
			t.Fatalf("buffs on different stats must be separate entries: %+v", got)
		}
	})
}

func TestExpiry(t *testing.T) {
	a := mkFighter("burned", mkStats(100, 0, 0, 10, 0, 0), idleAttack())
	b := mkFighter("beta", mkStats(100, 100, 0, 0, 0, 0), idleAttack())
	f := newFight(t, a, b, 1, testRules())

	f.applyStatus(0, "burn", 5, 1)

	events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("turn 1: Resolve: %v", err)
	}
	damages := eventsOfKind(events, EventDamage)
	if len(damages) != 1 || damages[0].Source != "burn" || damages[0].Amount != 5 {
		t.Fatalf("turn 1 damage events = %+v, want one burn tick of 5", damages)
	}
	expired := eventsOfKind(events, EventExpire)
	if len(expired) != 1 || expired[0].Status != "burn" || expired[0].Target != 0 || expired[0].Turn != 1 {
		t.Fatalf("turn 1 expire events = %+v, want one burn expiry on side 0 in turn 1", expired)
	}
	if _, ok := lookupStatus(f, 0, "burn", ""); ok {
		t.Fatalf("burn still active after expiry: %+v", f.Snapshot(0).Statuses)
	}
	if got := f.Snapshot(0).Statuses; len(got) != 0 {
		t.Fatalf("statuses after expiry = %+v, want none", got)
	}

	events, err = f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("turn 2: Resolve: %v", err)
	}
	if len(eventsOfKind(events, EventDamage)) != 0 {
		t.Fatalf("burn ticked after expiry: %+v", events)
	}
	if len(eventsOfKind(events, EventExpire)) != 0 {
		t.Fatalf("expired again: %+v", events)
	}
}

func TestFoeEffectSkippedOnDodge(t *testing.T) {
	hexAttack := func() cards.Attack {
		return cards.Attack{ID: "hex", Name: "Hex", Power: 10, Speed: 10, Effects: []cards.Effect{
			{Status: "burn", Target: "foe", Strength: 7, Turns: 2},
			{Status: "guard", Target: "self", Strength: 40, Turns: 1},
		}}
	}

	t.Run("foe effects are skipped on a dodge", func(t *testing.T) {
		rules := Rules{DodgeBase: 100, DodgeCap: 100, TurnCap: 50, AuraRegenPct: 0}
		a := mkFighter("hexer", mkStats(100, 100, 0, 50, 0, 10), hexAttack())
		b := mkFighter("target", mkStats(100, 0, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, rules)

		events, err := f.Resolve(Choice{Attack: "hex"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		if len(eventsOfKind(events, EventDodge)) != 1 {
			t.Fatalf("attack should have been dodged: %+v", events)
		}
		if _, ok := lookupStatus(f, 1, "burn", ""); ok {
			t.Fatalf("dodged attack still applied its foe effect: %+v", f.Snapshot(1).Statuses)
		}
		for _, ev := range events {
			if ev.Kind == EventDamage && ev.Source == "burn" {
				t.Fatalf("burn ticked in the application turn: %+v", events)
			}
		}
		// The self effect still applied: a guard status event for the attacker.
		var guardOnSelf bool
		for _, ev := range events {
			if ev.Kind == EventStatus && ev.Status == "guard" && ev.Target == 0 {
				guardOnSelf = true
			}
		}
		if !guardOnSelf {
			t.Fatalf("self effect lost on a dodge: %+v", events)
		}
	})

	t.Run("foe effects apply when the attack lands", func(t *testing.T) {
		a := mkFighter("hexer", mkStats(100, 100, 0, 50, 0, 10), hexAttack())
		b := mkFighter("target", mkStats(100, 0, 0, 0, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		events, err := f.Resolve(Choice{Attack: "hex"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		if len(eventsOfKind(events, EventDodge)) != 0 {
			t.Fatalf("attack was dodged: %+v", events)
		}
		// The application turn counts: burn with 2 turns is at 1 after turn 1.
		st := findStatus(t, f, 1, "burn", "")
		if st.Strength != 7 || st.Turns != 1 {
			t.Fatalf("applied burn = %+v, want Strength 7, Turns 1 after the turn", st)
		}
		for _, ev := range events {
			if ev.Kind == EventDamage && ev.Source == "burn" {
				t.Fatalf("burn ticked in the application turn: %+v", events)
			}
		}
	})
}

func TestSimultaneousKnockout(t *testing.T) {
	t.Run("a knockout before the action skips it and its bleed", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(10, 0, 0, 10, 0, 0),
			cards.Attack{ID: "slow", Name: "Slow", Power: 5, Speed: 0})
		b := mkFighter("beta", mkStats(100, 100, 0, 100, 0, 30),
			cards.Attack{ID: "smite", Name: "Smite", Power: 100, Speed: 10})
		f := newFight(t, a, b, 1, testRules())

		f.applyStatus(0, "bleed", 5, 2)

		// B acts first and knocks A out, so A's queued action and bleed never
		// happen and B wins.
		events, err := f.Resolve(Choice{Attack: "slow"}, Choice{Attack: "smite"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		for _, ev := range events {
			if ev.Kind == EventAction && ev.Actor == 0 {
				t.Fatalf("dead fighter acted: %+v", events)
			}
			if ev.Kind == EventDamage && ev.Source == "bleed" {
				t.Fatalf("dead fighter's bleed ticked: %+v", events)
			}
		}

		result, ok := f.Result()
		if !ok {
			t.Fatal("fight should be over")
		}
		if result.Winner != 1 || result.Reason != EndKnockout {
			t.Fatalf("result = %+v, want winner 1 by knockout", result)
		}
	})

	t.Run("both fighters burning out at the same turn start is a draw", func(t *testing.T) {
		a := mkFighter("alpha", mkStats(10, 0, 0, 10, 0, 0), idleAttack())
		b := mkFighter("beta", mkStats(10, 0, 0, 10, 0, 0), idleAttack())
		f := newFight(t, a, b, 1, testRules())

		f.applyStatus(0, "burn", 10, 2)
		f.applyStatus(1, "burn", 10, 2)

		events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}

		burned := map[Side]bool{}
		for _, ev := range events {
			if ev.Kind == EventDamage && ev.Source == "burn" {
				burned[ev.Target] = true
			}
		}
		if !burned[0] || !burned[1] {
			t.Fatalf("both fighters must burn at the same turn start: %+v", events)
		}

		result, ok := f.Result()
		if !ok {
			t.Fatal("fight should be over")
		}
		if result.Winner != -1 || result.Reason != EndKnockout {
			t.Fatalf("result = %+v, want a draw by knockout", result)
		}
	})
}
