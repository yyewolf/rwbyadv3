package drops

import (
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens a disposable database: TEST_DATABASE_URL=postgres://...
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func newPlayer(t *testing.T, db *models.DB) string {
	t.Helper()

	id := uuid.NewString()
	if err := db.Players.Insert(t.Context(), &models.Player{ID: id}); err != nil {
		t.Fatal(err)
	}
	return id
}

func boxes(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()

	n, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// A player with no limit row drops like any other, keeps their dungeons, and
// stops at the cap.
func TestGrantStopsAtTheDailyCap(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db)

	for i := range DailyCap + 1 {
		granted, err := Grant(t.Context(), db, player, models.LootBoxClassic)
		if err != nil {
			t.Fatal(err)
		}
		if want := i < DailyCap; granted != want {
			t.Fatalf("grant %d = %v, want %v", i+1, granted, want)
		}
	}

	if n := boxes(t, db, player); n != DailyCap {
		t.Fatalf("%d boxes, want %d", n, DailyCap)
	}

	limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, player)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if limits.DungeonsLeft != models.MaxDungeons {
		t.Fatalf("dungeons left = %d, want %d", limits.DungeonsLeft, models.MaxDungeons)
	}
}

func TestGrantRacingMessages(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db)

	var wg sync.WaitGroup
	for range 4 * DailyCap {
		wg.Go(func() {
			if _, err := Grant(t.Context(), db, player, models.LootBoxClassic); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if n := boxes(t, db, player); n != DailyCap {
		t.Fatalf("%d boxes, want %d", n, DailyCap)
	}
}

type failingSender struct{ channels []snowflake.ID }

func (s *failingSender) CreateMessage(ch snowflake.ID, _ discord.MessageCreate, _ ...rest.RequestOpt) (*discord.Message, error) {
	s.channels = append(s.channels, ch)
	return nil, errors.New("missing permissions")
}

// The box is the player's even when the bot cannot say so.
func TestDropKeepsTheBoxWhenThePostFails(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db)
	sender := &failingSender{}

	drop(t.Context(), &deps.Deps{DB: db}, sender, player, uuid.NewString(), "123", 0, 99)

	if n := boxes(t, db, player); n != 1 {
		t.Fatalf("%d boxes, want 1", n)
	}
	if len(sender.channels) != 1 || sender.channels[0] != 123 {
		t.Fatalf("posted in %v, want [123]", sender.channels)
	}
}

// A server that turned drops off gets none, and saving another toggle keeps
// them off.
func TestDropDisabledServer(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db)
	guild := uuid.NewString()

	setting := models.DefaultGuildSetting(guild)
	setting.BoxDropsEnabled = false
	if err := db.SaveGuildSetting(t.Context(), setting); err != nil {
		t.Fatal(err)
	}
	setting, err := db.GuildSettingFor(t.Context(), guild)
	if err != nil {
		t.Fatal(err)
	}
	setting.DuelsEnabled = false
	if err := db.SaveGuildSetting(t.Context(), setting); err != nil {
		t.Fatal(err)
	}

	sender := &failingSender{}
	drop(t.Context(), &deps.Deps{DB: db}, sender, player, guild, "123", 0, 99)

	if n := boxes(t, db, player); n != 0 || len(sender.channels) != 0 {
		t.Fatalf("%d boxes and %d posts, want none", n, len(sender.channels))
	}
}
