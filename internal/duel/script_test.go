package duel

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"go.starlark.net/starlark"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// scriptRules adds the script limits to the plain test rules.
func scriptRules() Rules {
	rules := testRules()
	rules.StepLimit = 100_000
	rules.HookDepth = 3
	return rules
}

// loadTestCards loads the testdata cards, with their script sources attached.
func loadTestCards(t *testing.T) map[string]*cards.Card {
	t.Helper()
	cs, err := cards.LoadCards("testdata")
	if err != nil {
		t.Fatalf("cards.LoadCards(testdata): %v", err)
	}
	return cs
}

// newScriptLibrary compiles the testdata cards, failing the test on load errors.
func newScriptLibrary(t *testing.T, cs map[string]*cards.Card) *Library {
	t.Helper()
	lib, err := NewLibrary(cs, scriptRules())
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}
	return lib
}

// libFighter builds a scripted fighter whose stats are its card's base stats.
func libFighter(t *testing.T, lib *Library, cs map[string]*cards.Card, id string) Fighter {
	t.Helper()
	card, ok := cs[id]
	if !ok {
		t.Fatalf("no testdata card %q", id)
	}
	fighter, err := lib.Fighter(id, card.BaseStats)
	if err != nil {
		t.Fatalf("Library.Fighter(%s): %v", id, err)
	}
	return fighter
}

// goCard builds a script-bearing card in place, for load-time validation tests.
func goCard(id, source string) *cards.Card {
	return &cards.Card{ID: id, Name: id, ScriptSource: source}
}

// stateInt reads one int field of a fighter's script state.
func stateInt(t *testing.T, f *Fight, s Side, name string) int {
	t.Helper()
	value, ok := f.scriptStates[s].fields[name]
	if !ok {
		t.Fatalf("state field %q missing", name)
	}
	i, ok := value.(starlark.Int)
	if !ok {
		t.Fatalf("state field %q = %s, want int", name, value.Type())
	}
	v, err := starlark.AsInt32(i)
	if err != nil {
		t.Fatalf("state field %q: %v", name, err)
	}
	return v
}

// dummy is an unscripted fighter for the passive side of a script test.
func dummy(id string) Fighter {
	return mkFighter(id, mkStats(100, 1, 0, 10, 0, 0),
		idleAttack(), cards.Attack{ID: "idle2", Power: 0},
		cards.Attack{ID: "idle3", Power: 0}, cards.Attack{ID: "idle4", Power: 0})
}

// striker hits for exactly its attack power: damage 100, power in percent.
func striker() Fighter {
	return mkFighter("striker", mkStats(1000, 1, 0, 100, 0, 10),
		cards.Attack{ID: "hit50", Name: "Hit50", Power: 50, Speed: 10},
		cards.Attack{ID: "hit30", Name: "Hit30", Power: 30, Speed: 10},
		cards.Attack{ID: "wait", Name: "Wait", Power: 0, Speed: 0},
		cards.Attack{ID: "wait2", Name: "Wait2", Power: 0, Speed: 0})
}

func assertScriptError(t *testing.T, err error) *ScriptError {
	t.Helper()
	if err == nil {
		t.Fatal("expected a script error, got none")
	}
	se, ok := err.(*ScriptError)
	if !ok {
		t.Fatalf("error = %T (%v), want *ScriptError", err, err)
	}
	return se
}

func assertEndedScriptError(t *testing.T, f *Fight) {
	t.Helper()
	result, ok := f.Result()
	if !ok {
		t.Fatal("fight should be over")
	}
	if result.Reason != EndScriptError || result.Winner != -1 {
		t.Fatalf("result = %+v, want EndScriptError with winner -1", result)
	}
}

func TestAdamStoresAndReleases(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	adam := libFighter(t, lib, cs, "adam")
	striker := striker()
	f := newFight(t, striker, adam, 1, scriptRules())

	// Two hits: taken = 50*6//10 + 30*6//10 = 30 + 18.
	if _, err := f.Resolve(Choice{Attack: "hit50"}, Choice{Attack: "a"}); err != nil {
		t.Fatalf("turn 1: Resolve: %v", err)
	}
	if got := stateInt(t, f, 1, "taken"); got != 30 {
		t.Fatalf("taken after a 50 hit = %d, want 30", got)
	}
	if _, err := f.Resolve(Choice{Attack: "hit30"}, Choice{Attack: "a"}); err != nil {
		t.Fatalf("turn 2: Resolve: %v", err)
	}
	if got := stateInt(t, f, 1, "taken"); got != 48 {
		t.Fatalf("taken after 50 and 30 hits = %d, want 48", got)
	}

	events, err := f.Resolve(Choice{Attack: "wait"}, Choice{Semblance: true})
	if err != nil {
		t.Fatalf("turn 3: Resolve: %v", err)
	}
	if _, ended := f.Result(); ended {
		t.Fatalf("fight should not be over: %+v", events)
	}
	damage := assertDamageEvent(t, events, 48, 0, 48)
	if damage.Source != "semblance" || damage.Target != 0 {
		t.Fatalf("semblance damage = %+v, want 48 pierced to side 0", damage)
	}
	if view := f.Snapshot(0); view.Health != 952 {
		t.Fatalf("striker health = %d, want 952", view.Health)
	}
	if got := stateInt(t, f, 1, "taken"); got != 0 {
		t.Fatalf("taken after the release = %d, want 0", got)
	}
}

func TestOnDamagedSeesPostArmorAmount(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	stats := cs["adam"].BaseStats
	stats.Armor = 100
	adam, err := lib.Fighter("adam", stats)
	if err != nil {
		t.Fatalf("Library.Fighter(adam): %v", err)
	}
	f := newFight(t, striker(), adam, 1, scriptRules())

	// 50 through armor 100 deals 25, so taken = 25*6//10 = 15.
	if _, err := f.Resolve(Choice{Attack: "hit50"}, Choice{Attack: "a"}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := stateInt(t, f, 1, "taken"); got != 15 {
		t.Fatalf("taken after a 50 hit through armor 100 = %d, want 15", got)
	}
}

func TestUndeclaredStateFails(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	f := newFight(t, dummy("beta"), libFighter(t, lib, cs, "reader"), 1, scriptRules())

	events, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "a"})
	assertScriptError(t, err)
	if err == nil || !strings.Contains(err.Error(), "resetIn") {
		t.Fatalf("error %q does not name the undeclared field", err)
	}
	assertEndedScriptError(t, f)
	if len(eventsOfKind(events, EventEnd)) != 1 {
		t.Fatalf("missing end event: %+v", events)
	}
}

func TestStateTypeEnforced(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	f := newFight(t, dummy("beta"), libFighter(t, lib, cs, "typebad"), 1, scriptRules())

	_, err := f.Resolve(Choice{Attack: "idle"}, Choice{Attack: "a"})
	assertScriptError(t, err)
	if err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatalf("error %q does not name the state field", err)
	}
	assertEndedScriptError(t, f)
}

func TestStepLimit(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	f := newFight(t, libFighter(t, lib, cs, "looper"), dummy("beta"), 1, scriptRules())

	start := time.Now()
	_, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "idle"})
	elapsed := time.Since(start)
	if elapsed > time.Second {
		t.Fatalf("step limit took %s to trigger, want under 1s", elapsed)
	}
	assertScriptError(t, err)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "steps") {
		t.Fatalf("error %q does not mention the step limit", err)
	}
	assertEndedScriptError(t, f)
}

func TestScriptErrorNamesCardHookTurn(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	f := newFight(t, libFighter(t, lib, cs, "bad"), dummy("beta"), 1, scriptRules())

	events, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "idle"})
	se := assertScriptError(t, err)
	if se.CardID != "bad" || se.Hook != "on_turn_start" || se.Turn != 1 {
		t.Fatalf("script error = %+v, want card bad, on_turn_start, turn 1", se)
	}
	if !strings.HasPrefix(err.Error(), "card bad: on_turn_start on turn 1: ") {
		t.Fatalf("error = %q, want the card/hook/turn prefix", err)
	}
	if len(eventsOfKind(events, EventEnd)) != 1 {
		t.Fatalf("missing end event: %+v", events)
	}
	result, ok := f.Result()
	if !ok {
		t.Fatal("fight should be over")
	}
	if result.Reason != EndScriptError {
		t.Fatalf("reason = %v, want EndScriptError", result.Reason)
	}
}

func TestUnknownHookRejected(t *testing.T) {
	cs := map[string]*cards.Card{
		"hooky": goCard("hooky", "def on_hitt(ctx):\n    pass\n"),
	}
	if _, err := NewLibrary(cs, scriptRules()); err == nil {
		t.Fatal("a misspelled on_ hook should be a load error")
	}
}

func TestSemblanceWithoutScript(t *testing.T) {
	card := goCard("wishful", "")
	card.Semblance = &cards.Semblance{Name: "Burst"}
	_, err := NewLibrary(map[string]*cards.Card{"wishful": card}, scriptRules())
	if err == nil {
		t.Fatal("a semblance without a script should be a load error")
	}
	if !strings.Contains(err.Error(), "semblance") {
		t.Fatalf("error %q does not mention the semblance", err)
	}
}

func TestMissingSemblanceFn(t *testing.T) {
	card := goCard("wishful", "def other(ctx):\n    pass\n")
	card.Semblance = &cards.Semblance{Name: "Burst"}
	if _, err := NewLibrary(map[string]*cards.Card{"wishful": card}, scriptRules()); err == nil {
		t.Fatal("a semblance without a semblance hook should be a load error")
	}
}

func TestMissingAttackScript(t *testing.T) {
	card := goCard("rendful", "def unrelated(ctx):\n    pass\n")
	card.Attacks = []cards.Attack{{ID: "rend", Script: "rend_attack"}}
	if _, err := NewLibrary(map[string]*cards.Card{"rendful": card}, scriptRules()); err == nil {
		t.Fatal("an attack script that does not exist should be a load error")
	}
}

func TestLoadForbidden(t *testing.T) {
	cs := map[string]*cards.Card{
		"loader": goCard("loader", "load(\"helper.star\", \"x\")\n"),
	}
	if _, err := NewLibrary(cs, scriptRules()); err == nil {
		t.Fatal("load should be a load error")
	}
}

func TestWhileAllowed(t *testing.T) {
	card := &cards.Card{
		ID:        "whiler",
		Name:      "Whiler",
		BaseStats: mkStats(100, 100, 0, 10, 0, 0),
		Attacks:   []cards.Attack{{ID: "a", Name: "A", Power: 0, Speed: 0}},
		// A bounded while loop: the step limit bounds while, not a ban.
		ScriptSource: "def on_turn_start(ctx):\n    i = 0\n    while i < 3:\n        i += 1\n",
	}
	lib, err := NewLibrary(map[string]*cards.Card{"whiler": card}, scriptRules())
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}
	fighter, err := lib.Fighter("whiler", card.BaseStats)
	if err != nil {
		t.Fatalf("Library.Fighter: %v", err)
	}
	f := newFight(t, fighter, dummy("beta"), 1, scriptRules())
	if _, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "idle"}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
}

func TestBeforeHitModifies(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	f := newFight(t, striker(), libFighter(t, lib, cs, "halver"), 1, scriptRules())

	events, err := f.Resolve(Choice{Attack: "hit50"}, Choice{Attack: "a"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	assertDamageEvent(t, events, 25, 1, 24)
	if view := f.Snapshot(1); view.Health != 76 {
		t.Fatalf("halver health = %d, want 76 (50 halved to 25, 1 absorbed by aura)", view.Health)
	}
}

func TestHookDepthBounded(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	card, ok := cs["reflect"]
	if !ok {
		t.Fatal("no testdata card reflect")
	}
	ra, err := lib.Fighter("reflect", card.BaseStats)
	if err != nil {
		t.Fatalf("Library.Fighter: %v", err)
	}
	rb, err := lib.Fighter("reflect", card.BaseStats)
	if err != nil {
		t.Fatalf("Library.Fighter: %v", err)
	}
	f := newFight(t, ra, rb, 1, scriptRules())

	events, err := f.Resolve(Choice{Attack: "smash"}, Choice{Attack: "b"})
	if err != nil {
		t.Fatalf("turn 1: Resolve: %v", err)
	}
	if _, ended := f.Result(); ended {
		t.Fatalf("the reflect exchange ended the fight: %+v", events)
	}

	// The hit plus HookDepth levels of reflected damage: depth 0 A->B, then
	// B->A, A->B, and a final hookless B->A.
	damages := eventsOfKind(events, EventDamage)
	if len(damages) != 1+scriptRules().HookDepth {
		t.Fatalf("got %d damage events, want %d", len(damages), 1+scriptRules().HookDepth)
	}
	if damages[0].Source != "attack" {
		t.Fatalf("first damage = %+v, want the attack", damages[0])
	}
	for i, got := range damages[1:] {
		if got.Source != "script" {
			t.Fatalf("reflected damage %d = %+v, want a script source", i+1, got)
		}
		if got.Amount != 100 {
			t.Fatalf("reflected damage %d = %+v, want amount 100", i+1, got)
		}
	}
	if va, vb := f.Snapshot(0), f.Snapshot(1); va.Health != 801 || vb.Health != 801 {
		t.Fatalf("healths = %d and %d, want 801 each", va.Health, vb.Health)
	}

	if _, err := f.Resolve(Choice{Attack: "b"}, Choice{Attack: "b"}); err != nil {
		t.Fatalf("turn 2: Resolve: %v", err)
	}
}

func TestScriptRandomnessReplays(t *testing.T) {
	cs := loadTestCards(t)
	lib := newScriptLibrary(t, cs)
	roller := libFighter(t, lib, cs, "roller")

	play := func(seed uint64) []Event {
		f := newFight(t, roller, dummy("beta"), seed, scriptRules())
		var all []Event
		for turn := 0; turn < 5; turn++ {
			events, err := f.Resolve(Choice{Attack: "a"}, Choice{Attack: "idle"})
			if err != nil {
				t.Fatalf("turn %d: Resolve: %v", turn+1, err)
			}
			all = append(all, events...)
		}
		return all
	}

	events1 := play(7)
	events2 := play(7)
	if len(eventsOfKind(events1, EventLog)) == 0 {
		t.Fatal("the roller script never logged")
	}
	if !reflect.DeepEqual(events1, events2) {
		t.Fatal("same seed produced different events through ctx.roll")
	}
}
