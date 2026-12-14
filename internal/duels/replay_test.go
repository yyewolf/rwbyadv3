package duels

import (
	"reflect"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestReplayMatchesBuildFight replays a 6-turn duel both ways: the log's
// fight ends in the same state as BuildFight's, with one event list per turn.
func TestReplayMatchesBuildFight(t *testing.T) {
	lib, _ := loadTestLibrary(t)

	fighters := []models.DuelFighter{
		{CardType: "ruby", Level: 10, IV: 50, Rarity: 0},
		{CardType: "nora", Level: 12, IV: 60, Rarity: 1},
	}
	fa, fb, err := buildFighters(lib, fighters)
	if err != nil {
		t.Fatal(err)
	}
	seed := int64(7)
	f, err := duel.New(fa, fb, uint64(seed), duel.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	var played []models.DuelChoices
	for i := 0; i < 6; i++ {
		pair, err := playTurn(f)
		if err != nil {
			t.Fatal(err)
		}
		played = append(played, pair)
		if _, over := f.Result(); over {
			break
		}
	}

	row := &models.Duel{
		ID:       uuid.New(),
		Seed:     seed,
		Fighters: ant.JSON[[]models.DuelFighter]{V: fighters},
		Choices:  ant.JSON[[]models.DuelChoices]{V: played},
	}

	want, err := BuildFight(lib, fighters, seed, played)
	if err != nil {
		t.Fatal(err)
	}
	log, err := Replay(lib, row)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Turns) != len(played) {
		t.Fatalf("log has %d turns, want %d", len(log.Turns), len(played))
	}
	for i, evs := range log.Turns {
		if len(evs) == 0 {
			t.Errorf("turn %d has no events", i+1)
		}
	}
	for _, side := range []duel.Side{duel.SideA, duel.SideB} {
		if !reflect.DeepEqual(want.Snapshot(side), log.Fight.Snapshot(side)) {
			t.Errorf("side %d snapshot differs", side)
		}
	}
}

// TestRecapCounts counts clashes, damage and the biggest hit on a hand-made
// log: status ticks and other sides' damage stay out of each side's sum.
func TestRecapCounts(t *testing.T) {
	log := &TurnLog{Turns: [][]duel.Event{
		{
			{Kind: duel.EventClash, Actor: 0, Target: 1},
			{Kind: duel.EventDamage, Actor: 0, Target: 1, Source: "attack", Attack: "slash", Amount: 30},
			{Kind: duel.EventDamage, Actor: 1, Target: 0, Source: "attack", Attack: "shot", Amount: 20},
			{Kind: duel.EventDamage, Actor: 1, Target: 0, Source: "burn", Amount: 99},
		},
		{
			{Kind: duel.EventClash, Actor: 0, Target: 1},
			{Kind: duel.EventDamage, Actor: 0, Target: 1, Source: "semblance", Attack: "semblance", Amount: 50},
			{Kind: duel.EventClash, Actor: 1, Target: 0},
			{Kind: duel.EventDamage, Actor: 1, Target: 0, Source: "attack", Attack: "bash", Amount: 50},
		},
	}}

	got := RecapOf(log)
	if got.ClashesWon != [2]int{2, 1} {
		t.Errorf("ClashesWon = %v, want [2 1]", got.ClashesWon)
	}
	if got.Damage != [2]int{80, 70} {
		t.Errorf("Damage = %v, want [80 70]", got.Damage)
	}
	if got.BiggestHit.Side != 0 || got.BiggestHit.Attack != "semblance" || got.BiggestHit.Amount != 50 {
		t.Errorf("BiggestHit = %+v, want side 0 semblance 50 (earliest on a tie)", got.BiggestHit)
	}
	if got.Turns != 2 {
		t.Errorf("Turns = %d, want 2", got.Turns)
	}
}

// TestFirstTurnDeadline pins the timeouts: turn 1 gets two minutes, later
// turns thirty seconds.
func TestFirstTurnDeadline(t *testing.T) {
	if FirstTurnTimeout != 2*time.Minute {
		t.Errorf("FirstTurnTimeout = %v, want 2m", FirstTurnTimeout)
	}
	if TurnTimeout != 30*time.Second {
		t.Errorf("TurnTimeout = %v, want 30s", TurnTimeout)
	}
}
