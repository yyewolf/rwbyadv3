package pve

import (
	"math/rand"
	"reflect"
	"testing"

	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duel/ai"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// loadTestLibrary loads the repository's cards and compiles the library.
func loadTestLibrary(t *testing.T) (*duel.Library, map[string]*cards.Card) {
	t.Helper()

	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	cards.Cards = cs

	lib, err := duel.NewLibrary(cs, duel.DefaultRules())
	if err != nil {
		t.Fatalf("compile library: %v", err)
	}
	return lib, cs
}

func firstChoice(f *duel.Fight, side duel.Side) duel.Choice {
	choices := f.Choices(side)
	if len(choices) == 0 {
		panic("no legal choices")
	}
	return choices[0]
}

// TestGrimmLevel rolls a Grimm's level near the card's: ± 2, never below 1.
func TestGrimmLevel(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	for i := 0; i < 200; i++ {
		if got := GrimmLevel(1, rng); got < 1 || got > 3 {
			t.Fatalf("GrimmLevel(1) = %d, want in [1, 3]", got)
		}
		if got := GrimmLevel(10, rng); got < 8 || got > 12 {
			t.Fatalf("GrimmLevel(10) = %d, want in [8, 12]", got)
		}
		if got := GrimmLevel(0, rng); got < 1 {
			t.Fatalf("GrimmLevel(0) = %d, never below 1", got)
		}
	}
}

// TestReplay builds a fight against beowolf, plays five turns with the
// player's first legal choice and the Grimm's greedy reply, stores the
// choices and rebuilds with duels.BuildFight: both sides' snapshots agree.
func TestReplay(t *testing.T) {
	lib, cs := loadTestLibrary(t)

	grimmType := "beowolf"
	grimmDef := cs[grimmType]
	if grimmDef == nil {
		t.Fatal("beowolf is not in the cards")
	}

	const seed int64 = 42
	fighters := []models.DuelFighter{
		{CardType: "ruby", Level: 10, IV: 50, Rarity: 0},
		{CardType: grimmType, Level: GrimmLevel(10, rand.New(rand.NewSource(1))), IV: 50, Rarity: 0},
	}

	fight, err := duels.BuildFight(lib, fighters, seed, nil)
	if err != nil {
		t.Fatal(err)
	}

	var played []models.DuelChoices
	for i := 0; i < 5; i++ {
		if _, over := fight.Result(); over {
			break
		}
		playerChoice := firstChoice(fight, duel.SideA)
		grimmChoice := ai.Greedy(fight, duel.SideB, grimmDef)
		if _, err := fight.Resolve(playerChoice, grimmChoice); err != nil {
			t.Fatalf("turn %d: %v", i+1, err)
		}
		played = append(played, models.DuelChoices{
			duels.ChoiceString(playerChoice),
			duels.ChoiceString(grimmChoice),
		})
	}
	if len(played) != 5 {
		t.Fatalf("played %d turns, want 5", len(played))
	}

	row := &models.PveFight{
		ID:       uuid.New(),
		Seed:     seed,
		Fighters: ant.JSON[[]models.DuelFighter]{V: fighters},
		Choices:  ant.JSON[[]models.DuelChoices]{V: played},
	}

	rebuilt, err := duels.BuildFight(lib, row.Fighters.V, row.Seed, row.Choices.V)
	if err != nil {
		t.Fatal(err)
	}

	for _, side := range []duel.Side{duel.SideA, duel.SideB} {
		want := fight.Snapshot(side)
		got := rebuilt.Snapshot(side)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("side %d snapshot differs:\nwant %+v\ngot  %+v", side, want, got)
		}
	}
}

// TestSnapshotUsesEffectiveIV pins the fighter snapshot's Value at
// IV + EV, allowed past 100.
func TestSnapshotUsesEffectiveIV(t *testing.T) {
	c := &models.Card{CardType: "ruby", IndividualValue: 90, EffortValue: 1500}
	if got := snapshot(c).IV; got != 105 {
		t.Errorf("snapshot().IV = %v, want 105", got)
	}
	if got := snapshot(&models.Card{CardType: "ruby", IndividualValue: 90}).IV; got != 90 {
		t.Errorf("snapshot().IV with no EV = %v, want 90", got)
	}
}

// TestMissedTwiceFlees: two consecutive timeouts flee the fight; a pick in
// time resets the counter, so a pick between two misses never flees.
func TestMissedTwiceFlees(t *testing.T) {
	state := State{Status: models.PveActive}

	state = state.MissedTurn()
	if state.Finished {
		t.Fatal("one missed turn fled the fight")
	}

	state = state.MissedTurn()
	if !state.Finished {
		t.Fatal("two missed turns did not finish the fight")
	}
	if state.Result == nil || *state.Result != models.PveResultFled {
		t.Fatalf("result = %v, want fled", state.Result)
	}

	// A pick in time resets the missed counter.
	picked := State{Status: models.PveActive}
	picked = picked.MissedTurn()
	picked = picked.Picked()
	if picked.Missed != 0 {
		t.Fatalf("Missed = %d after a pick, want 0", picked.Missed)
	}
	picked = picked.MissedTurn()
	if picked.Finished {
		t.Fatal("a pick then a miss fled the fight")
	}
}
