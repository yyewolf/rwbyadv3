package duel

import (
	"reflect"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// clashRules is the plain test ruleset with the default clash table on.
func clashRules() Rules {
	rules := testRules()
	rules.Clash = DefaultRules().Clash
	// Explicit values: these tests pin the mechanics, not the tuned defaults.
	rules.Clash.BonusPct = 20
	rules.Clash.FirstStrike = true
	return rules
}

func clashAttack(id, clash string, power, speed int) cards.Attack {
	return cards.Attack{ID: id, Name: id, Power: power, Speed: speed, Clash: clash}
}

// clashFighters is a slow dash against a fast ranged: dash wins the clash.
func clashFighters() (Fighter, Fighter) {
	a := mkFighter("alpha", mkStats(1000, 0, 0, 100, 0, 0),
		clashAttack("dash", "dash", 100, 0), clashAttack("plain", "none", 100, 0))
	b := mkFighter("beta", mkStats(1000, 0, 0, 100, 0, 0),
		clashAttack("shot", "ranged", 100, 50), clashAttack("plain", "none", 100, 50),
		clashAttack("swing", "melee", 100, 50))
	return a, b
}

func indexOf(events []Event, kind EventKind, actor Side) int {
	for i, ev := range events {
		if ev.Kind == kind && ev.Actor == actor {
			return i
		}
	}
	return -1
}

func TestClashWinnerActsFirst(t *testing.T) {
	a, b := clashFighters()
	f := newFight(t, a, b, 1, clashRules())
	events, err := f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	if events[0].Kind != EventTurn || events[1].Kind != EventClash {
		t.Fatalf("want turn then clash, got %+v", events[:2])
	}
	if c := events[1]; c.Actor != 0 || c.Target != 1 || c.Attack != "dash" || c.Text != "shot" {
		t.Fatalf("clash event = %+v", c)
	}
	if ia, ib := indexOf(events, EventAction, 0), indexOf(events, EventAction, 1); ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("A must act before B: %+v", events)
	}
}

func TestClashWithoutFirstStrikeKeepsPriority(t *testing.T) {
	rules := clashRules()
	rules.Clash.FirstStrike = false
	a, b := clashFighters()
	f := newFight(t, a, b, 1, rules)
	events, _ := f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	if len(eventsOfKind(events, EventClash)) != 1 {
		t.Fatal("clash event expected")
	}
	if indexOf(events, EventAction, 1) > indexOf(events, EventAction, 0) {
		t.Fatalf("B is faster and must act first: %+v", events)
	}
}

func TestClashBonusAppliedOnce(t *testing.T) {
	a, b := clashFighters()
	// Baseline: the same dash into a none attack, no clash.
	base := newFight(t, a, b, 1, clashRules())
	events, _ := base.Resolve(Choice{Attack: "dash"}, Choice{Attack: "plain"})
	if len(eventsOfKind(events, EventClash)) != 0 {
		t.Fatal("baseline must not clash")
	}
	var baseA, baseB int
	for _, d := range eventsOfKind(events, EventDamage) {
		if d.Actor == 0 {
			baseA = d.Amount
		} else {
			baseB = d.Amount
		}
	}
	if baseA != 100 {
		t.Fatalf("baseline dash damage = %d", baseA)
	}

	f := newFight(t, a, b, 1, clashRules())
	events, _ = f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	damages := eventsOfKind(events, EventDamage)
	if len(damages) != 2 {
		t.Fatalf("damage events = %+v", damages)
	}
	for _, d := range damages {
		switch d.Actor {
		case 0:
			if want := baseA * 120 / 100; d.Amount != want {
				t.Errorf("winner damage = %d, want %d", d.Amount, want)
			}
		case 1:
			if d.Amount != baseB {
				t.Errorf("loser damage = %d, want unboosted %d", d.Amount, baseB)
			}
		}
	}
	// The boost does not leak into the next turn.
	events, _ = f.Resolve(Choice{Attack: "plain"}, Choice{Attack: "plain"})
	for _, d := range eventsOfKind(events, EventDamage) {
		if d.Amount != 100 {
			t.Errorf("turn 2 damage = %d, want 100", d.Amount)
		}
	}
}

func TestNoClashSameType(t *testing.T) {
	a := mkFighter("alpha", mkStats(1000, 0, 0, 100, 0, 0), clashAttack("swing", "melee", 50, 5))
	b := mkFighter("beta", mkStats(1000, 0, 0, 100, 0, 0), clashAttack("swing", "melee", 50, 20))
	f := newFight(t, a, b, 1, clashRules())
	events, _ := f.Resolve(Choice{Attack: "swing"}, Choice{Attack: "swing"})
	if len(eventsOfKind(events, EventClash)) != 0 {
		t.Fatalf("melee vs melee must not clash: %+v", events)
	}
	if indexOf(events, EventAction, 1) > indexOf(events, EventAction, 0) {
		t.Fatalf("faster B acts first: %+v", events)
	}
	for _, d := range eventsOfKind(events, EventDamage) {
		if d.Amount != 50 {
			t.Errorf("damage = %d, want 50", d.Amount)
		}
	}
}

func TestNoClashSemblance(t *testing.T) {
	a, b := clashFighters()
	a.Card.Semblance = &cards.Semblance{Name: "Sem", Power: 100}
	f := newFight(t, a, b, 1, clashRules())
	events, err := f.Resolve(Choice{Semblance: true}, Choice{Attack: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eventsOfKind(events, EventClash)) != 0 {
		t.Fatalf("a semblance never clashes: %+v", events)
	}
}

func TestStunnedClashWinnerLosesAction(t *testing.T) {
	a, b := clashFighters()
	f := newFight(t, a, b, 1, clashRules())
	f.fighters[0].stunned = true
	events, _ := f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	ci, si := indexOf(events, EventClash, 0), indexOf(events, EventStunned, 0)
	if ci < 0 || si < 0 || ci > si {
		t.Fatalf("clash then stunned expected: %+v", events)
	}
	for _, d := range eventsOfKind(events, EventDamage) {
		if d.Actor == 0 {
			t.Fatalf("stunned A dealt damage: %+v", d)
		}
		if d.Amount != 100 {
			t.Errorf("B damage = %d, want unboosted 100", d.Amount)
		}
	}
}

// scriptedPair builds a fight from two inline script cards.
func scriptedPair(t *testing.T, srcA, srcB string, rules Rules) *Fight {
	t.Helper()
	mk := func(id, src string, atk cards.Attack) *cards.Card {
		c := goCard(id, src)
		c.BaseStats = mkStats(1000, 0, 0, 100, 0, 0)
		c.Attacks = []cards.Attack{atk}
		return c
	}
	cs := map[string]*cards.Card{
		"alpha": mk("alpha", srcA, cards.Attack{ID: "dash", Name: "dash", Power: 10, Clash: "dash", Script: "boost"}),
		"beta":  mk("beta", srcB, cards.Attack{ID: "shot", Name: "shot", Power: 10, Clash: "ranged", Speed: 5, Script: "boost"}),
	}
	rules.StepLimit, rules.HookDepth = 100_000, 3
	lib, err := NewLibrary(cs, rules)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}
	fa, _ := lib.Fighter("alpha", cs["alpha"].BaseStats)
	fb, _ := lib.Fighter("beta", cs["beta"].BaseStats)
	return newFight(t, fa, fb, 1, rules)
}

func TestOnClashHook(t *testing.T) {
	src := "def on_clash(ctx, won):\n    ctx.log(\"won\" if won else \"lost\")\n\ndef boost(ctx):\n    pass\n"
	f := scriptedPair(t, src, src, clashRules())
	events, err := f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	logs := eventsOfKind(events, EventLog)
	if len(logs) != 2 || logs[0].Actor != 0 || logs[0].Text != "won" || logs[1].Actor != 1 || logs[1].Text != "lost" {
		t.Fatalf("logs = %+v", logs)
	}
	if indexOf(events, EventClash, 0) > indexOf(events, EventLog, 0) {
		t.Fatalf("on_clash runs right after the clash event: %+v", events)
	}
}

func TestResourcesFromScript(t *testing.T) {
	src := "def boost(ctx):\n    ctx.add_resource(\"combo\", 2)\n    ctx.add_resource(\"combo\", 1)\n    ctx.add_resource(\"combo\", -1)\n    if ctx.resource(\"combo\") == 2:\n        ctx.log(\"two\")\n"
	f := scriptedPair(t, src, "def boost(ctx):\n    ctx.add_resource(\"combo\", -5)\n", clashRules())
	events, err := f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Snapshot(0).Resources["combo"]; got != 2 {
		t.Fatalf("A combo = %d, want 2", got)
	}
	if len(eventsOfKind(events, EventLog)) != 1 {
		t.Fatalf("ctx.resource did not read back 2: %+v", events)
	}
	if got := f.Snapshot(1).Resources; got["combo"] != 0 {
		t.Fatalf("B combo = %d, want floored at 0", got["combo"])
	}
	g := newFight(t, dummy("a"), dummy("b"), 1, clashRules())
	if g.Snapshot(0).Resources != nil {
		t.Fatal("Resources must be nil when empty")
	}
}

func TestHistory(t *testing.T) {
	a, b := clashFighters()
	f := newFight(t, a, b, 1, clashRules())
	f.Resolve(Choice{Attack: "dash"}, Choice{Attack: "shot"})
	f.Resolve(Choice{Attack: "plain"}, Choice{Attack: "swing"})
	if got, want := f.History(1), []Choice{{Attack: "shot"}, {Attack: "swing"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("History(1) = %+v", got)
	}
}

func TestReplayIsDeterministicWithClash(t *testing.T) {
	rules := clashRules()
	rules.DodgeBase, rules.DodgePerSpeed, rules.DodgeCap = 10, 2, 30
	play := func() []Event {
		a, b := clashFighters()
		f := newFight(t, a, b, 77, rules)
		as := []string{"dash", "plain", "dash", "dash", "plain", "dash", "plain", "dash", "dash", "plain"}
		bs := []string{"shot", "swing", "swing", "plain", "shot", "shot", "plain", "swing", "shot", "swing"}
		var all []Event
		for i := range as {
			events, err := f.Resolve(Choice{Attack: as[i]}, Choice{Attack: bs[i]})
			if err != nil {
				t.Fatalf("turn %d: %v", i+1, err)
			}
			all = append(all, events...)
		}
		return all
	}
	e1, e2 := play(), play()
	if len(eventsOfKind(e1, EventClash)) == 0 {
		t.Fatal("no clash in the replay")
	}
	if !reflect.DeepEqual(e1, e2) {
		t.Fatal("same seed and choices produced different events")
	}
}
