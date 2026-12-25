package topgg

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestRecordVoteIgnoresRepeats: the first vote arms /daily, the same
// delivery again a minute later changes nothing, and the next real vote 12
// hours on counts again.
func TestRecordVoteIgnoresRepeats(t *testing.T) {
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
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	player := &models.Player{ID: uuid.NewString()}
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}
	daily, err := db.GetOrCreateDaily(ctx, player.ID)
	if err != nil {
		t.Fatal(err)
	}

	vote := func(at time.Time) bool {
		t.Helper()
		d, err := db.GetOrCreateDaily(ctx, player.ID)
		if err != nil {
			t.Fatal(err)
		}
		d.Streak = nextStreak(d.Streak, d.LastVoteAt, at)
		counted, err := recordVote(ctx, db, d, at)
		if err != nil {
			t.Fatal(err)
		}
		return counted
	}
	claim := func() {
		t.Helper()
		if _, err := db.Dailies.Where(ant.Eq(&models.Dailies.ID, daily.ID)).Update(ctx, ant.Set(&models.Dailies.HasVoted, false)); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now()
	if !vote(now) {
		t.Fatal("the first vote did not count")
	}
	claim()
	if vote(now.Add(time.Minute)) {
		t.Error("a replayed delivery a minute later counted")
	}
	d, err := db.GetOrCreateDaily(ctx, player.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.HasVoted || d.Streak != 1 {
		t.Errorf("after the replay: has voted %v, streak %d, want false and 1", d.HasVoted, d.Streak)
	}
	if !vote(now.Add(12 * time.Hour)) {
		t.Error("the next real vote did not count")
	}
}
