package arenas

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// testEnv is what the arena tests run against: the arena service and the
// pve engine over a disposable database: TEST_DATABASE_URL=postgres://...
// The job client queues without running, and no Discord client is attached,
// so the message posts and refreshes skip themselves.
type testEnv struct {
	svc *Service
	DB  *models.DB
}

func newTestEnv(t *testing.T) *testEnv {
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

	pe, err := pve.NewEngine(pve.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, Jobs: jc, DuelLib: lib})
	if err != nil {
		t.Fatal(err)
	}
	pe.RegisterWorkers(workers)

	svc := New(Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, Jobs: jc})
	svc.RegisterWorkers(workers)
	return &testEnv{svc: svc, DB: db}
}

// startPlayer makes a player with a selected card, available or not.
func startPlayer(t *testing.T, d *testEnv, available bool) *models.Player {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// web/market's, which shares the database: whichever test runs first
	// writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := d.DB.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "arenas-db-test")
	if err := d.DB.Players.Insert(ctx, p); err != nil {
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
	if err := d.DB.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := d.DB.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}
	return p
}

// insertArena writes an arena row directly, since Spawn posts a message.
func insertArena(t *testing.T, d *testEnv, endsAt time.Time) *models.Arena {
	t.Helper()

	a := &models.Arena{
		GuildID:   snowflake.New(time.Now()).String(),
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(),
		Status:    models.ArenaActive,
		EndsAt:    endsAt,
	}
	if err := d.DB.Arenas.Insert(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	return a
}

// liensOf reads a player's wallet.
func liensOf(t *testing.T, d *testEnv, playerID string) int64 {
	t.Helper()
	p, err := d.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

// TestArenaDeadlineLoses: an arena past its deadline is lost, and its open
// fights finish as timeouts with no loot.
func TestArenaDeadlineLoses(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	p := startPlayer(t, d, true)

	f, err := Enter(ctx, d.DB, arena.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	liensBefore := liensOf(t, d, p.ID)

	// The deadline passes before the worker runs.
	if _, err := d.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, arena.ID)).
		Update(ctx, ant.Set(&models.Arenas.EndsAt, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}

	if err := d.svc.Deadline(ctx, arena.ID); err != nil {
		t.Fatal(err)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.ArenaLost {
		t.Fatalf("Status = %q, want lost", row.Status)
	}

	got, err := d.DB.PveFights.Find(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.PveFinished || got.Result == nil || *got.Result != models.PveResultTimeout {
		t.Fatalf("fight = %s/%v, want finished timeout", got.Status, got.Result)
	}
	if gotLiens := liensOf(t, d, p.ID); gotLiens != liensBefore {
		t.Fatalf("liens = %d, want %d: a lost arena pays nothing", gotLiens, liensBefore)
	}
}
