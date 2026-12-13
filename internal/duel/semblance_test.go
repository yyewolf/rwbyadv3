package duel

import (
	"reflect"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestYAMLSemblanceResolvesLikeAttack plays the same seed twice with two
// equivalent cards: once through an attack, once through the semblance. After
// blanking the attack id and source, the event streams must be identical.
func TestYAMLSemblanceResolvesLikeAttack(t *testing.T) {
	defender := mkFighter("defender", mkStats(200, 0, 25, 10, 0, 0), idleAttack())
	attacker := mkFighter("attacker", mkStats(100, 100, 0, 50, 0, 10),
		cards.Attack{ID: "hit", Name: "Hit", Power: 70, Speed: 10, AuraCost: 20},
		idleAttack())
	attacker.Card.Semblance = &cards.Semblance{Name: "Burst", AuraCost: 20, Power: 70, Speed: 10}

	play := func(chosen Choice) ([]Event, Event) {
		f := newFight(t, attacker, defender, 1, testRules())
		events, err := f.Resolve(chosen, Choice{Attack: "idle"})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		var damage Event
		for _, ev := range events {
			if ev.Kind == EventDamage {
				damage = ev
			}
		}
		blanked := make([]Event, len(events))
		for i, ev := range events {
			blanked[i] = ev
			blanked[i].Attack = ""
			blanked[i].Source = ""
		}
		return blanked, damage
	}

	viaAttack, _ := play(Choice{Attack: "hit"})
	viaSemblance, damage := play(Choice{Semblance: true})

	// 70% of damage 50 is 35 raw, then armor 25: 35*100/125 = 28.
	if damage.Amount != 28 || damage.AuraDamage != 0 || damage.HealthDamage != 28 {
		t.Fatalf("semblance damage = %+v, want 28 through armor 25", damage)
	}
	if damage.Attack != "semblance" || damage.Source != "semblance" {
		t.Fatalf("semblance damage = %+v, want Attack and Source \"semblance\"", damage)
	}

	if !reflect.DeepEqual(viaAttack, viaSemblance) {
		t.Fatalf("the semblance fight differs from the equivalent attack:\nattack:    %+v\nsemblance: %+v", viaAttack, viaSemblance)
	}
	if len(eventsOfKind(viaSemblance, EventAction)) != 2 {
		t.Fatalf("expected both sides to act: %+v", viaSemblance)
	}
}

// TestYAMLSemblanceThroughLibrary goes through the load path end to end: a
// card with no script and a YAML-only semblance compiles and fights.
func TestYAMLSemblanceThroughLibrary(t *testing.T) {
	card := &cards.Card{
		ID:        "plain",
		Name:      "Plain",
		BaseStats: mkStats(300, 100, 0, 10, 0, 0),
		Attacks:   plainAttacks(),
		Semblance: &cards.Semblance{Name: "Burst", AuraCost: 20, Power: 100},
	}
	lib, err := NewLibrary(map[string]*cards.Card{"plain": card}, scriptRules())
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}
	fighter, err := lib.Fighter("plain", card.BaseStats)
	if err != nil {
		t.Fatalf("Library.Fighter: %v", err)
	}

	f := newFight(t, fighter, dummy("beta"), 1, scriptRules())
	events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	damages := eventsOfKind(events, EventDamage)
	if len(damages) != 1 || damages[0].Amount != 10 || damages[0].Source != "semblance" {
		t.Fatalf("damage events = %+v, want one 10-damage semblance hit", damages)
	}
	if view := f.Snapshot(0); view.Aura != 80 {
		t.Fatalf("aura after the semblance = %d, want 80 (cost paid)", view.Aura)
	}
}

func TestYAMLSemblanceHeals(t *testing.T) {
	attacker := mkFighter("mender", mkStats(100, 10, 0, 0, 20, 0), idleAttack())
	attacker.Card.Semblance = &cards.Semblance{Name: "Mend", AuraCost: 0, Heal: 50}
	defender := mkFighter("hitter", mkStats(200, 100, 0, 50, 0, 0),
		cards.Attack{ID: "jab", Power: 40, Speed: 30})
	f := newFight(t, attacker, defender, 1, testRules())

	events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "jab"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	// The jab lands first (speed 30): 20 raw damage, 10 absorbed by the
	// attacker's aura and 10 by health; the semblance then heals 50% of
	// healing 20 = 10.
	if view := f.Snapshot(0); view.Health != 100 || view.Aura != 0 {
		t.Fatalf("attacker = %+v, want health back to 100 (hit for 10, healed 10) and aura 0", view)
	}
	heals := eventsOfKind(events, EventHeal)
	if len(heals) != 1 || heals[0].Amount != 10 || heals[0].Source != "semblance" {
		t.Fatalf("heal events = %+v, want one 10-point semblance heal", heals)
	}
}

func TestYAMLSemblanceAppliesEffects(t *testing.T) {
	attacker := mkFighter("sapper", mkStats(100, 100, 0, 0, 0, 10), idleAttack())
	attacker.Card.Semblance = &cards.Semblance{
		Name:     "Sap",
		AuraCost: 0,
		Effects: []cards.Effect{
			{Status: "bleed", Target: "foe", Strength: 5, Turns: 2},
			{Status: "guard", Target: "self", Strength: 40, Turns: 2},
		},
	}
	defender := mkFighter("defender", mkStats(200, 0, 0, 10, 0, 0), idleAttack())
	f := newFight(t, attacker, defender, 1, testRules())

	events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	va, vb := f.Snapshot(0), f.Snapshot(1)
	if len(va.Statuses) != 1 || va.Statuses[0].Name != "guard" || va.Statuses[0].Strength != 40 {
		t.Fatalf("attacker statuses = %+v, want guard 40", va.Statuses)
	}
	if len(vb.Statuses) != 1 || vb.Statuses[0].Name != "bleed" || vb.Statuses[0].Strength != 5 {
		t.Fatalf("defender statuses = %+v, want bleed 5", vb.Statuses)
	}
	if statuses := eventsOfKind(events, EventStatus); len(statuses) != 2 {
		t.Fatalf("status events = %+v, want one per effect", statuses)
	}
}

func TestYAMLSemblanceStuns(t *testing.T) {
	attacker := mkFighter("stunner", mkStats(100, 100, 0, 50, 0, 30), idleAttack())
	attacker.Card.Semblance = &cards.Semblance{Name: "Shock", AuraCost: 0, Stun: 100}
	defender := mkFighter("victim", mkStats(200, 0, 0, 10, 0, 0), idleAttack())
	f := newFight(t, attacker, defender, 1, testRules())

	// The faster attacker stuns on turn 1, eating the victim's action.
	events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("turn 1: Resolve: %v", err)
	}
	stunned := eventsOfKind(events, EventStunned)
	if len(stunned) != 1 || stunned[0].Actor != 1 || stunned[0].Turn != 1 {
		t.Fatalf("stunned events = %+v, want the victim stunned once on turn 1", stunned)
	}
	for _, ev := range events {
		if ev.Kind == EventAction && ev.Actor == 1 {
			t.Fatalf("the stunned victim acted anyway: %+v", events)
		}
	}

	// Turn 2: stun protection keeps the second stun from landing.
	events, err = f.Resolve(Choice{Semblance: true}, Choice{Attack: "idle"})
	if err != nil {
		t.Fatalf("turn 2: Resolve: %v", err)
	}
	if stunned := eventsOfKind(events, EventStunned); len(stunned) != 0 {
		t.Fatalf("the victim was stunned two turns in a row: %+v", events)
	}
	acted := false
	for _, ev := range events {
		if ev.Kind == EventAction && ev.Actor == 1 {
			acted = true
		}
	}
	if !acted {
		t.Fatalf("the victim did not act on turn 2: %+v", events)
	}
}

func TestSemblanceScriptAndYAMLFieldsExclusive(t *testing.T) {
	card := goCard("exclusive", "def semblance(ctx):\n    pass\n")
	card.Semblance = &cards.Semblance{Name: "Burst", Power: 50, Stun: 10}
	_, err := NewLibrary(map[string]*cards.Card{"exclusive": card}, scriptRules())
	if err == nil {
		t.Fatal("a scripted semblance with YAML fields should be a load error")
	}
	if !strings.Contains(err.Error(), "power") {
		t.Fatalf("error %q does not name the offending fields", err)
	}
}

func TestSemblanceScriptlessNeedsFields(t *testing.T) {
	t.Run("script without a semblance function", func(t *testing.T) {
		card := goCard("fieldless", "def on_turn_start(ctx):\n    pass\n")
		card.Semblance = &cards.Semblance{Name: "Burst"}
		_, err := NewLibrary(map[string]*cards.Card{"fieldless": card}, scriptRules())
		if err == nil {
			t.Fatal("a semblance with no script function and no YAML fields should be a load error")
		}
		if !strings.Contains(err.Error(), "power") {
			t.Fatalf("error %q does not name the missing fields", err)
		}
	})

	t.Run("no script at all", func(t *testing.T) {
		card := &cards.Card{ID: "bare", Name: "Bare", Semblance: &cards.Semblance{Name: "Burst"}}
		_, err := NewLibrary(map[string]*cards.Card{"bare": card}, scriptRules())
		if err == nil {
			t.Fatal("a scriptless semblance without YAML fields should be a load error")
		}
		if !strings.Contains(err.Error(), "bare") {
			t.Fatalf("error %q does not name the card", err)
		}
	})
}
