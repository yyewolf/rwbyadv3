package votes

import (
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens the test database: TEST_DATABASE_URL=postgres://...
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

func liensOf(t *testing.T, db *models.DB, id string) int64 {
	t.Helper()
	p, err := db.Players.Find(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

func claimsOf(t *testing.T, db *models.DB, id string) int {
	t.Helper()
	evs, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, id),
		ant.Eq(&models.Events.Kind, string(ledger.KindDailyClaimed)),
	).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(evs)
}

// TestVotePaysOnArrival: a vote pays at once and stores its reward, the same
// delivery again a minute later pays nothing, and the next real vote 12
// hours on pays again and extends the streak.
func TestVotePaysOnArrival(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	seed(7)
	id := newPlayer(t, db)

	now := time.Now()
	first, err := Vote(ctx, db, seeded, id, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Streak != 1 {
		t.Errorf("first streak = %d, want 1", first.Streak)
	}
	if got := liensOf(t, db, id); got != first.Liens {
		t.Errorf("balance after the first vote = %d, want %d", got, first.Liens)
	}
	daily, err := db.GetOrCreateDaily(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	last, ok := Last(daily)
	if !ok || last.VoteReward != first.VoteReward || last.Streak != 1 {
		t.Errorf("stored reward = %+v, %v; want %+v", last, ok, first)
	}
	if daily.HasVoted {
		t.Error("a paid vote left /daily armed")
	}

	if _, err := Vote(ctx, db, seeded, id, now.Add(time.Minute)); !errors.Is(err, ErrRepeated) {
		t.Errorf("replayed delivery: err = %v, want ErrRepeated", err)
	}
	if got := liensOf(t, db, id); got != first.Liens {
		t.Errorf("a replayed delivery paid: balance %d, want %d", got, first.Liens)
	}

	second, err := Vote(ctx, db, seeded, id, now.Add(Cooldown))
	if err != nil {
		t.Fatal(err)
	}
	if second.Streak != 2 {
		t.Errorf("second streak = %d, want 2", second.Streak)
	}
	if got := liensOf(t, db, id); got != first.Liens+second.Liens {
		t.Errorf("balance after two votes = %d, want %d", got, first.Liens+second.Liens)
	}
	if n := claimsOf(t, db, id); n != 2 {
		t.Errorf("daily.claimed rows = %d, want 2", n)
	}
}

// TestClaimPendingPaysWaitingVote: a vote left waiting from before votes
// paid on arrival pays once through /daily, then there is nothing left.
func TestClaimPendingPaysWaitingVote(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	seed(7)

	fresh := newPlayer(t, db)
	if _, err := ClaimPending(ctx, db, seeded, fresh); !errors.Is(err, ErrNothingPending) {
		t.Errorf("no waiting vote: err = %v, want ErrNothingPending", err)
	}

	id := newPlayer(t, db)
	daily, err := db.GetOrCreateDaily(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	votedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	if _, err := db.Dailies.Where(ant.Eq(&models.Dailies.ID, daily.ID)).Update(ctx,
		ant.Set(&models.Dailies.HasVoted, true),
		ant.Set(&models.Dailies.LastVoteAt, votedAt),
		ant.Set(&models.Dailies.Streak, int64(3)),
	); err != nil {
		t.Fatal(err)
	}

	paid, err := ClaimPending(ctx, db, seeded, id)
	if err != nil {
		t.Fatal(err)
	}
	if paid.Streak != 3 {
		t.Errorf("streak = %d, want 3", paid.Streak)
	}
	if got := liensOf(t, db, id); got != paid.Liens {
		t.Errorf("balance = %d, want %d", got, paid.Liens)
	}
	daily, err = db.GetOrCreateDaily(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if last, ok := Last(daily); daily.HasVoted || !ok || last.VoteReward != paid.VoteReward {
		t.Errorf("after the claim: has voted %v, stored %+v %v; want false and %+v", daily.HasVoted, last, ok, paid)
	}
	if _, err := ClaimPending(ctx, db, seeded, id); !errors.Is(err, ErrNothingPending) {
		t.Errorf("second claim: err = %v, want ErrNothingPending", err)
	}
	if n := claimsOf(t, db, id); n != 1 {
		t.Errorf("daily.claimed rows = %d, want 1", n)
	}
}
