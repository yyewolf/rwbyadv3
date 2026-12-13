package dungeons

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens the models over the disposable database TEST_DATABASE_URL
// points at, with the migrations applied.
func testDB(t *testing.T) *models.DB {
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

	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	return db
}

// startPlayer makes a player with a limits row holding uses dungeon uses,
// like /begin does. With selected it also gives them a selected card.
func startPlayer(t *testing.T, db *models.DB, uses int, selected bool) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types, like the other
	// db tests' seed.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "dungeons-enter-test")
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := db.PlayerLimits.Insert(ctx, &models.PlayerLimit{PlayerID: p.ID, DungeonsLeft: uses}); err != nil {
		t.Fatal(err)
	}

	var card *models.Card
	if selected {
		card = &models.Card{
			PlayerID:        p.ID,
			CardType:        "ruby",
			Available:       true,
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
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Dungeons.Where(ant.Eq(&models.Dungeons.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})

	return p, card
}

// limitsOf reads the player's limits row.
func limitsOf(t *testing.T, db *models.DB, playerID string) *models.PlayerLimit {
	t.Helper()
	limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return limits
}

// activeRunsOf counts the player's active runs.
func activeRunsOf(t *testing.T, db *models.DB, playerID string) []*models.Dungeon {
	t.Helper()
	runs, err := db.Dungeons.
		Where(
			ant.Eq(&models.Dungeons.PlayerID, playerID),
			ant.Eq(&models.Dungeons.Status, models.DungeonActive),
		).
		All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// TestEnterTwiceOneRun: two enter handlers racing through the DB helper
// consume one use and create one run; the second resumes the first's run.
func TestEnterTwiceOneRun(t *testing.T) {
	db := testDB(t)

	p, _ := startPlayer(t, db, 3, true)

	const handlers = 2
	runs := make([]*models.Dungeon, handlers)
	resumed := make([]bool, handlers)
	errs := make([]error, handlers)
	var wg sync.WaitGroup
	for i := range handlers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			runs[i], resumed[i], errs[i] = EnterRun(t.Context(), db, p.ID, "g1", "c1", 24*time.Hour)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("enter handler %d: %v", i, err)
		}
	}

	active := activeRunsOf(t, db, p.ID)
	if len(active) != 1 {
		t.Fatalf("%d active runs after two racing enters, want 1", len(active))
	}
	for i, run := range runs {
		if run == nil || run.ID != active[0].ID {
			t.Fatalf("handler %d got run %v, want the one run %s", i, run, active[0].ID)
		}
	}
	if resumed[0] == resumed[1] {
		t.Fatalf("both handlers say resumed=%v: exactly one must have started the run", resumed[0])
	}

	if got := limitsOf(t, db, p.ID).DungeonsLeft; got != 2 {
		t.Fatalf("dungeons left = %d, want 2: one use consumed", got)
	}

	// The run row carries the launch context and the selected card.
	run := active[0]
	if run.GuildID != "g1" || run.ChannelID != "c1" {
		t.Errorf("run guild/channel = %q/%q, want g1/c1", run.GuildID, run.ChannelID)
	}
	if run.CardID == uuid.Nil() {
		t.Error("run carries no card id")
	}
	if run.Seed == 0 {
		t.Error("run carries no seed")
	}
	if run.LastSeenAt.IsZero() {
		t.Error("run carries no LastSeenAt")
	}
}

// TestEnterResumesActiveRun: a second enter finds the active run, resumes it
// without consuming a use, and leaves the run's launch context alone.
func TestEnterResumesActiveRun(t *testing.T) {
	db := testDB(t)

	p, _ := startPlayer(t, db, 3, true)

	first, resumed, err := EnterRun(t.Context(), db, p.ID, "g1", "c1", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if resumed {
		t.Fatal("the first enter resumed a run that did not exist")
	}

	second, resumed, err := EnterRun(t.Context(), db, p.ID, "g2", "c2", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !resumed {
		t.Fatal("the second enter did not resume the active run")
	}
	if second == nil || second.ID != first.ID {
		t.Fatalf("second enter returned %+v, want the first's run %s", second, first.ID)
	}

	if got := activeRunsOf(t, db, p.ID); len(got) != 1 {
		t.Fatalf("%d active runs, want 1", len(got))
	}
	if got := limitsOf(t, db, p.ID).DungeonsLeft; got != 2 {
		t.Fatalf("dungeons left = %d, want 2: the resume consumed nothing", got)
	}
	if second.ChannelID != "c1" || second.GuildID != "g1" {
		t.Errorf("resumed run guild/channel = %q/%q, want the first launch's g1/c1", second.GuildID, second.ChannelID)
	}
}

// TestEnterRefuses: no selected card and no uses left are refused with
// their own errors, and neither creates a run nor consumes anything.
func TestEnterRefuses(t *testing.T) {
	db := testDB(t)

	cardless, _ := startPlayer(t, db, 3, false)
	if _, _, err := EnterRun(t.Context(), db, cardless.ID, "g1", "c1", 24*time.Hour); !errors.Is(err, ErrNoCard) {
		t.Fatalf("cardless player: err = %v, want ErrNoCard", err)
	}
	if got := activeRunsOf(t, db, cardless.ID); len(got) != 0 {
		t.Fatalf("%d runs for a cardless player, want none", len(got))
	}
	if got := limitsOf(t, db, cardless.ID).DungeonsLeft; got != 3 {
		t.Fatalf("dungeons left = %d, want 3: nothing consumed", got)
	}

	spent, _ := startPlayer(t, db, 0, true)
	if _, _, err := EnterRun(t.Context(), db, spent.ID, "g1", "c1", 24*time.Hour); !errors.Is(err, ErrNoUses) {
		t.Fatalf("spent player: err = %v, want ErrNoUses", err)
	}
	if got := activeRunsOf(t, db, spent.ID); len(got) != 0 {
		t.Fatalf("%d runs for a spent player, want none", len(got))
	}
}
