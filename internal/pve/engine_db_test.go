package pve

import (
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testEngine builds the engine over a disposable database:
// TEST_DATABASE_URL=postgres://... The job client queues without running, so
// the scheduled deadline jobs pile up harmlessly.
func testEngine(t *testing.T) (*Engine, *models.DB) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	jc, workers, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	cards.Cards = cs
	lib, err := duel.NewLibrary(cs, duel.DefaultRules())
	if err != nil {
		t.Fatalf("compile library: %v", err)
	}

	e, err := NewEngine(&deps.Deps{DB: db, Jobs: jc, Workers: workers, DuelLib: lib})
	if err != nil {
		t.Fatal(err)
	}
	return e, db
}

// startPlayer makes a player with a selected card, available or not.
func startPlayer(t *testing.T, db *models.DB, available bool) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// web/market/api's, which shares the database: whichever test runs first
	// writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:        p.ID,
		CardType:        "ruby",
		Available:       available,
		Level:           10,
		IndividualValue: 50,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}
	return p, card
}

// TestStartRefusesUnavailableCard: a selected card that is on a mission,
// listed or deleted never enters a fight.
func TestStartRefusesUnavailableCard(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, false)

	_, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if !errors.Is(err, ErrCardUnavailable) {
		t.Fatalf("error = %v, want ErrCardUnavailable", err)
	}
}

// TestStartOnlyOneActive: a player fights one Grimm at a time.
func TestStartOnlyOneActive(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, true)

	f, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "sabyr", 10); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("error = %v, want ErrNotOpen", err)
	}

	got, err := e.OpenFight(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != f.ID {
		t.Fatalf("OpenFight = %+v, want fight %s", got, f.ID)
	}
}

// TestPickTwiceSameTurn: two clicks on the same turn resolve it once. The
// row lock serialises them and the turn check refuses the second.
func TestPickTwiceSameTurn(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, true)

	f, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if err != nil {
		t.Fatal(err)
	}

	fight, err := e.Fight(f)
	if err != nil {
		t.Fatal(err)
	}
	choice := duels.ChoiceString(fight.Choices(duel.SideA)[0])

	const goroutines = 2
	errCh := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.Pick(t.Context(), f.ID, p.ID, choice, 1)
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want exactly one: %v", len(errs), errs)
	}

	row, err := db.PveFights.Find(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(row.Choices.V) != 1 {
		t.Fatalf("%d turns stored, want exactly 1", len(row.Choices.V))
	}
}
