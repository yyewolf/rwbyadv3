package duels

import (
	"reflect"
	"testing"

	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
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

// playTurn plays one turn with each side's first legal choice and returns
// the pair as stored.
func playTurn(f *duel.Fight) (models.DuelChoices, error) {
	a := firstChoice(f, duel.SideA)
	b := firstChoice(f, duel.SideB)
	if _, err := f.Resolve(a, b); err != nil {
		return models.DuelChoices{}, err
	}
	return models.DuelChoices{ChoiceString(a), ChoiceString(b)}, nil
}

func firstChoice(f *duel.Fight, side duel.Side) duel.Choice {
	choices := f.Choices(side)
	if len(choices) == 0 {
		panic("no legal choices")
	}
	return choices[0]
}

// TestFightReplay builds a fight, plays turns, rebuilds it from the stored
// row and checks both sides' snapshots agree.
func TestFightReplay(t *testing.T) {
	lib, cs := loadTestLibrary(t)

	fa, err := lib.Fighter("ruby", cards.ComputeStats(cs["ruby"], 10, 50, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	fb, err := lib.Fighter("nora", cards.ComputeStats(cs["nora"], 12, 60, 1, 0))
	if err != nil {
		t.Fatal(err)
	}

	seed := uint64(42)
	f, err := duel.New(fa, fb, seed, duel.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}

	var played []models.DuelChoices
	for i := 0; i < 10; i++ {
		pair, err := playTurn(f)
		if err != nil {
			t.Fatalf("turn %d: %v", i+1, err)
		}
		played = append(played, pair)
		if _, over := f.Result(); over {
			break
		}
	}
	if len(played) == 0 {
		t.Fatal("no turns were played")
	}

	row := &models.Duel{
		ID:   uuid.New(),
		Seed: int64(seed),
		Fighters: ant.JSON[[]models.DuelFighter]{V: []models.DuelFighter{
			{CardType: "ruby", Level: 10, IV: 50, Rarity: 0, Buffs: 0},
			{CardType: "nora", Level: 12, IV: 60, Rarity: 1, Buffs: 0},
		}},
		Choices: ant.JSON[[]models.DuelChoices]{V: played},
	}

	cache := NewFightCache(lib)
	rebuilt, err := cache.Get(row.ID, row.Fighters.V, row.Seed, row.Choices.V)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	for _, side := range []duel.Side{duel.SideA, duel.SideB} {
		want := f.Snapshot(side)
		got := rebuilt.Snapshot(side)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("side %d snapshot differs:\nwant %+v\ngot  %+v", side, want, got)
		}
	}

	// The cache returns the same fight on a second call.
	again, err := cache.Get(row.ID, row.Fighters.V, row.Seed, row.Choices.V)
	if err != nil {
		t.Fatal(err)
	}
	if again != rebuilt {
		t.Error("the cache did not reuse the rebuilt fight")
	}

	// A row at another turn than the cached fight, as when another process
	// played it, is rebuilt too.
	earlier := row.Choices.V[:len(row.Choices.V)-1]
	moved, err := cache.Get(row.ID, row.Fighters.V, row.Seed, earlier)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(moved.History(duel.SideA)); got != len(earlier) {
		t.Errorf("the cache returned a fight at turn %d for a row at turn %d", got, len(earlier))
	}

	// After Forget, the fight is rebuilt from the row, to the same state.
	cache.Forget(row.ID)
	fresh, err := cache.Get(row.ID, row.Fighters.V, row.Seed, row.Choices.V)
	if err != nil {
		t.Fatal(err)
	}
	if fresh == rebuilt {
		t.Error("Forget kept the cached fight")
	}
	for _, s := range []duel.Side{duel.SideA, duel.SideB} {
		if !reflect.DeepEqual(fresh.Snapshot(s), rebuilt.Snapshot(s)) {
			t.Errorf("side %d: rebuilt after Forget differs", s)
		}
	}
}

// TestReplayStopsAtEnd replays a fight that ended early: the rebuild ends in
// the same state instead of replaying past the result.
func TestReplayStopsAtEnd(t *testing.T) {
	lib, cs := loadTestLibrary(t)

	fa, err := lib.Fighter("ruby", cards.ComputeStats(cs["ruby"], 30, 100, 5, 3))
	if err != nil {
		t.Fatal(err)
	}
	fb, err := lib.Fighter("nora", cards.ComputeStats(cs["nora"], 1, 5, 0, 0))
	if err != nil {
		t.Fatal(err)
	}

	// A high-level Ruby against a level-1 Nora ends fast on some seeds; try
	// several and use the first fight that ends early.
	var (
		f      *duel.Fight
		played []models.DuelChoices
		seed   uint64
	)
	for seed = 1; seed <= 200; seed++ {
		candidate, err := duel.New(fa, fb, seed, duel.DefaultRules())
		if err != nil {
			t.Fatal(err)
		}
		var turns []models.DuelChoices
		for i := 0; i < 50; i++ {
			pair, err := playTurn(candidate)
			if err != nil {
				break
			}
			turns = append(turns, pair)
			if _, over := candidate.Result(); over {
				break
			}
		}
		if _, over := candidate.Result(); over && len(turns) >= 1 && len(turns) < 50 {
			f, played = candidate, turns
			break
		}
	}
	if f == nil {
		t.Skip("no early-ending fight found in the seeds tried")
	}

	row := &models.Duel{
		ID:   uuid.New(),
		Seed: int64(seed),
		Fighters: ant.JSON[[]models.DuelFighter]{V: []models.DuelFighter{
			{CardType: "ruby", Level: 30, IV: 100, Rarity: 5, Buffs: 3},
			{CardType: "nora", Level: 1, IV: 5, Rarity: 0, Buffs: 0},
		}},
		Choices: ant.JSON[[]models.DuelChoices]{V: played},
	}

	cache := NewFightCache(lib)
	rebuilt, err := cache.Get(row.ID, row.Fighters.V, row.Seed, row.Choices.V)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	wantResult, _ := f.Result()
	gotResult, ok := rebuilt.Result()
	if !ok {
		t.Fatal("the rebuilt fight did not end")
	}
	if wantResult != gotResult {
		t.Errorf("result = %+v, want %+v", gotResult, wantResult)
	}
	if !reflect.DeepEqual(f.Snapshot(duel.SideA), rebuilt.Snapshot(duel.SideA)) {
		t.Error("side A snapshot differs after an early end")
	}
}

// TestCardMissing reports the sentinel when a snapshot names a card that no
// longer exists.
func TestCardMissing(t *testing.T) {
	lib, cs := loadTestLibrary(t)

	row := &models.Duel{
		ID:   uuid.New(),
		Seed: 1,
		Fighters: ant.JSON[[]models.DuelFighter]{V: []models.DuelFighter{
			{CardType: "deleted_card", Level: 10, IV: 50},
			{CardType: "ruby", Level: 10, IV: 50},
		}},
	}

	cache := NewFightCache(lib)
	if _, err := cache.Get(row.ID, row.Fighters.V, row.Seed, row.Choices.V); err == nil {
		// deleted_card must not exist; when the roster grows to include it,
		// this test needs a different unknown id.
		if _, ok := cs["deleted_card"]; ok {
			t.Skip("deleted_card exists now")
		}
		t.Fatal("expected ErrCardMissing")
	} else if err != ErrCardMissing {
		t.Fatalf("error = %v, want ErrCardMissing", err)
	}
}

func TestChoiceRoundTrip(t *testing.T) {
	tests := []struct {
		choice duel.Choice
		want   string
	}{
		{duel.Choice{Attack: "petal_dash"}, "petal_dash"},
		{duel.Choice{Semblance: true}, "semblance"},
	}
	for _, tt := range tests {
		if got := ChoiceString(tt.choice); got != tt.want {
			t.Errorf("ChoiceString(%v) = %q, want %q", tt.choice, got, tt.want)
		}
		if got := ParseChoice(tt.want); got != tt.choice {
			t.Errorf("ParseChoice(%q) = %v, want %v", tt.want, got, tt.choice)
		}
	}
}
