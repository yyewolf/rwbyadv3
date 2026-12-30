package duels

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// viewDuel builds an active ruby (challenger) against blake duel row playing
// the given turns, and its fight.
func viewDuel(t *testing.T, turns ...models.DuelChoices) (*models.Duel, *duel.Fight) {
	t.Helper()
	lib, _ := loadTestLibrary(t)

	d := &models.Duel{
		ID:           uuid.New(),
		ChallengerID: "alice",
		OpponentID:   "bob",
		Seed:         7,
		Status:       models.DuelActive,
		TurnDeadline: time.UnixMilli(1_700_000_000_000),
		Fighters: ant.JSON[[]models.DuelFighter]{V: []models.DuelFighter{
			{CardType: "ruby", Level: 10, IV: 50},
			{CardType: "blake-belladonna", Level: 10, IV: 50},
		}},
		Choices: ant.JSON[[]models.DuelChoices]{V: turns},
	}
	f, err := BuildFight(lib, d.Fighters.V, d.Seed, d.Choices.V)
	if err != nil {
		t.Fatal(err)
	}
	return d, f
}

func decodeState(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	return m
}

func choicesOfState(m map[string]any) []map[string]any {
	var out []map[string]any
	for _, c := range m["choices"].([]any) {
		out = append(out, c.(map[string]any))
	}
	return out
}

func TestDuelStateHidesOpponentPick(t *testing.T) {
	d, f := viewDuel(t)
	pick := "nova_burst"
	d.PendingB.V = &pick

	b := StateMessage(d, f, "alice", 2)
	m := decodeState(t, b)

	locked := m["locked"].([]any)
	if locked[0] != false || locked[1] != true {
		t.Errorf("locked = %v, want [false true]", locked)
	}
	if m["side"].(float64) != 0 {
		t.Errorf("side = %v", m["side"])
	}
	for _, c := range choicesOfState(m) {
		if c["id"] == pick {
			t.Errorf("the opponent's choices leaked: %v", c)
		}
	}
	if len(choicesOfState(m)) == 0 {
		t.Error("the viewer got no choices")
	}
	// The moves list names every attack of both cards, so the pick shows up
	// there as static data only: nothing in the JSON may say it is pending.
	if strings.Contains(string(b), "pending") {
		t.Errorf("a pending-pick field is in the JSON: %s", b)
	}
	if m["t"] != "duel" || m["watching"].(float64) != 2 || m["deadline"].(float64) != 1_700_000_000_000 || m["turn"].(float64) != 1 {
		t.Errorf("header wrong: %s", b)
	}
}

func TestDuelStateSpectator(t *testing.T) {
	d, f := viewDuel(t)
	m := decodeState(t, StateMessage(d, f, "carol", 1))
	if m["side"].(float64) != -1 {
		t.Errorf("side = %v, want -1", m["side"])
	}
	if got := choicesOfState(m); len(got) != 0 {
		t.Errorf("a spectator got choices: %v", got)
	}
	fs := m["fighters"].([]any)
	if len(fs) != 2 {
		t.Fatal("fighters missing")
	}
	for i, f := range fs {
		moves := f.(map[string]any)["moves"].([]any)
		if len(moves) == 0 {
			t.Errorf("fighter %d has no moves", i)
		}
		last := moves[len(moves)-1].(map[string]any)
		if last["id"] != "semblance" || last["clash"] != "none" || last["name"] == "" {
			t.Errorf("fighter %d last move = %v, want the semblance", i, last)
		}
		for _, mv := range moves {
			if mv.(map[string]any)["name"] == "" {
				t.Errorf("fighter %d move without a name: %v", i, mv)
			}
		}
	}
	if m["clashBonus"].(float64) != float64(duel.DefaultRules().Clash.BonusPct) {
		t.Errorf("clashBonus = %v", m["clashBonus"])
	}
}

func TestDuelStateChoiceReasons(t *testing.T) {
	// Blake (side 1) plays from_behind, which then cools down.
	d, f := viewDuel(t, models.DuelChoices{"scythe_sweep", "from_behind"})
	var cd map[string]any
	for _, c := range choicesOfState(decodeState(t, StateMessage(d, f, "bob", 0))) {
		if c["id"] == "from_behind" {
			cd = c
		}
	}
	if cd == nil {
		t.Fatal("from_behind is not listed")
	}
	if cd["legal"] != false || cd["reason"] != "cooldown" || cd["cd"].(float64) != 2 {
		t.Errorf("cooldown choice = %v", cd)
	}

	// Ruby (side 0) spends aura on sniper_shot until she cannot afford her semblance.
	var turns []models.DuelChoices
	for i := 0; i < 20; i++ {
		d, f = viewDuel(t, turns...)
		if !Legal(f, duel.SideA, duel.Choice{Semblance: true}) {
			break
		}
		turns = append(turns, models.DuelChoices{"sniper_shot", "dash_attack"})
	}
	if Legal(f, duel.SideA, duel.Choice{Semblance: true}) {
		t.Fatal("ruby never ran out of aura")
	}
	var sb map[string]any
	for _, c := range choicesOfState(decodeState(t, StateMessage(d, f, "alice", 0))) {
		if c["id"] == "semblance" {
			sb = c
		}
	}
	if sb == nil {
		t.Fatal("semblance is not listed")
	}
	if sb["legal"] != false || sb["reason"] != "aura" || sb["cost"].(float64) != 30 || sb["clash"] != "none" || sb["name"] != "Petal Burst" {
		t.Errorf("semblance choice = %v", sb)
	}
}

func TestTurnMessageKeys(t *testing.T) {
	b := TurnMessage(3, []duel.Event{{
		Turn: 3, Kind: duel.EventDamage, Actor: duel.SideA, Target: duel.SideB, Attack: "scythe_sweep",
		Status: "burn", Source: "attack", Text: "x", Amount: 30, AuraDamage: 10, HealthDamage: 20,
	}})
	s := string(b)
	for _, want := range []string{`"t":"turn"`, `"n":3`, `"k":"damage"`, `"a":0`, `"tg":1`, `"atk":"scythe_sweep"`,
		`"st":"burn"`, `"src":"attack"`, `"txt":"x"`, `"amt":30`, `"ad":10`, `"hd":20`} {
		if !strings.Contains(s, want) {
			t.Errorf("turn message lacks %s: %s", want, s)
		}
	}
}

func TestEndMessage(t *testing.T) {
	d, _ := viewDuel(t)
	winner := "bob"
	reason := models.DuelEndKnockout
	d.WinnerID, d.EndReason = &winner, &reason
	var r Recap
	r.ClashesWon = [2]int{1, 2}
	r.Turns = 4
	r.BiggestHit.Side, r.BiggestHit.Attack, r.BiggestHit.Amount = 1, "nova_burst", 99

	var m struct {
		T      string   `json:"t"`
		Winner int      `json:"winner"`
		Reason string   `json:"reason"`
		Notes  []string `json:"notes"`
		Recap  struct {
			Clashes [2]int `json:"clashes"`
			Biggest struct {
				Side   int    `json:"side"`
				Attack string `json:"attack"`
				Amount int    `json:"amount"`
			} `json:"biggest"`
			Turns int `json:"turns"`
		} `json:"recap"`
	}
	b := EndMessage(d, Payout{}, r)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.T != "end" || m.Winner != 1 || m.Reason != "knockout" || m.Notes == nil || m.Recap.Clashes != [2]int{1, 2} ||
		m.Recap.Biggest.Attack != "nova_burst" || m.Recap.Turns != 4 {
		t.Errorf("end message = %s", b)
	}

	d.WinnerID = nil
	if err := json.Unmarshal(EndMessage(d, Payout{}, r), &m); err != nil || m.Winner != -1 {
		t.Errorf("draw winner = %d (%v)", m.Winner, err)
	}
}

// TestStateMessageBytesStable pins the exact state bytes the duel view sends
// today, for a fighter and a spectator, so generalising the builders onto
// ViewInput cannot change them by accident.
func TestStateMessageBytesStable(t *testing.T) {
	d, f := viewDuel(t)
	got := string(StateMessage(d, f, "alice", 2))
	want := `{"t":"duel","turn":1,"deadline":1700000000000,"status":"active","side":0,"fighters":[{"name":"Ruby Rose","card":"ruby","rarity":0,"level":10,"hp":265,"mhp":265,"aura":140,"maxa":140,"statuses":[],"resources":{},"moves":[{"id":"scythe_sweep","name":"Scythe Sweep","clash":"melee"},{"id":"petal_dash","name":"Petal Dash","clash":"dash"},{"id":"take_cover","name":"Take Cover","clash":"none"},{"id":"sniper_shot","name":"Sniper Shot","clash":"ranged"},{"id":"semblance","name":"Petal Burst","clash":"none"}]},{"name":"Blake Belladonna","card":"blake-belladonna","rarity":0,"level":10,"hp":240,"mhp":240,"aura":125,"maxa":125,"statuses":[],"resources":{},"moves":[{"id":"dash_attack","name":"Dash attack","clash":"dash"},{"id":"from_behind","name":"From behind","clash":"melee"},{"id":"leap_dive","name":"Leap Dive","clash":"dash"},{"id":"nova_burst","name":"Nova Burst","clash":"ranged"},{"id":"semblance","name":"Blake's Semblance","clash":"none"}]}],"locked":[false,false],"choices":[{"id":"scythe_sweep","name":"Scythe Sweep","clash":"melee","power":85,"cd":0,"cost":0,"legal":true,"reason":""},{"id":"petal_dash","name":"Petal Dash","clash":"dash","power":45,"cd":0,"cost":0,"legal":true,"reason":""},{"id":"take_cover","name":"Take Cover","clash":"none","power":0,"cd":0,"cost":0,"legal":true,"reason":""},{"id":"sniper_shot","name":"Sniper Shot","clash":"ranged","power":95,"cd":0,"cost":20,"legal":true,"reason":""},{"id":"semblance","name":"Petal Burst","clash":"none","power":0,"cd":0,"cost":30,"legal":true,"reason":""}],"watching":2,"clashBonus":10}`
	if got != want {
		t.Errorf("fighter state bytes changed:\ngot:  %s\nwant: %s", got, want)
	}

	d, f = viewDuel(t)
	got = string(StateMessage(d, f, "carol", 1))
	want = `{"t":"duel","turn":1,"deadline":1700000000000,"status":"active","side":-1,"fighters":[{"name":"Ruby Rose","card":"ruby","rarity":0,"level":10,"hp":265,"mhp":265,"aura":140,"maxa":140,"statuses":[],"resources":{},"moves":[{"id":"scythe_sweep","name":"Scythe Sweep","clash":"melee"},{"id":"petal_dash","name":"Petal Dash","clash":"dash"},{"id":"take_cover","name":"Take Cover","clash":"none"},{"id":"sniper_shot","name":"Sniper Shot","clash":"ranged"},{"id":"semblance","name":"Petal Burst","clash":"none"}]},{"name":"Blake Belladonna","card":"blake-belladonna","rarity":0,"level":10,"hp":240,"mhp":240,"aura":125,"maxa":125,"statuses":[],"resources":{},"moves":[{"id":"dash_attack","name":"Dash attack","clash":"dash"},{"id":"from_behind","name":"From behind","clash":"melee"},{"id":"leap_dive","name":"Leap Dive","clash":"dash"},{"id":"nova_burst","name":"Nova Burst","clash":"ranged"},{"id":"semblance","name":"Blake's Semblance","clash":"none"}]}],"locked":[false,false],"choices":[],"watching":1,"clashBonus":10}`
	if got != want {
		t.Errorf("spectator state bytes changed:\ngot:  %s\nwant: %s", got, want)
	}
}

// TestEndMessageBytesStable pins the exact end bytes of a finished duel with
// notes, for the same reason.
func TestEndMessageBytesStable(t *testing.T) {
	d, _ := viewDuel(t)
	winner := "alice"
	reason := models.DuelEndKnockout
	d.WinnerID, d.EndReason = &winner, &reason
	var r Recap
	r.ClashesWon = [2]int{2, 1}
	r.Damage = [2]int{120, 84}
	r.Turns = 3
	r.BiggestHit.Side, r.BiggestHit.Attack, r.BiggestHit.Amount = 0, "nova_burst", 45
	notes := []string{"alice wins the clash", "bob is knocked out"}

	got := string(EndMessage(d, Payout{Notes: notes}, r))
	want := `{"t":"end","winner":0,"reason":"knockout","notes":["alice wins the clash","bob is knocked out"],"recap":{"clashes":[2,1],"damage":[120,84],"biggest":{"side":0,"attack":"nova_burst","amount":45},"turns":3}}`
	if got != want {
		t.Errorf("end bytes changed:\ngot:  %s\nwant: %s", got, want)
	}

	got = string(EndMessage(d, Payout{Liens: 250, CardXP: 120, PlayerXP: 80}, r))
	want = `{"t":"end","winner":0,"reason":"knockout","notes":[],"rewards":{"liens":250,"cardXp":120,"playerXp":80},"recap":{"clashes":[2,1],"damage":[120,84],"biggest":{"side":0,"attack":"nova_burst","amount":45},"turns":3}}`
	if got != want {
		t.Errorf("paid end bytes:\ngot:  %s\nwant: %s", got, want)
	}
}
