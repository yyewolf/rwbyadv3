package monitor

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestUsageAggregates: Count accumulates per (day, kind, name) in the
// pending map and Seen de-duplicates a player for the day, all in memory,
// with no database at all.
func TestUsageAggregates(t *testing.T) {
	u := NewUsage(nil)

	u.Count("command", "/daily")
	u.Count("command", "/daily")
	u.Count("command", "/daily")
	u.Count("command", "/shop")
	u.Seen("42")
	u.Seen("42")

	if !u.day.Equal(time.Now().UTC().Truncate(24 * time.Hour)) {
		t.Fatalf("pending day = %v, want today at midnight UTC", u.day)
	}
	if got := u.pending[usageKey{day: u.day, kind: "command", name: "/daily"}]; got != 3 {
		t.Errorf("pending /daily = %d, want 3", got)
	}
	if got := u.pending[usageKey{day: u.day, kind: "command", name: "/shop"}]; got != 1 {
		t.Errorf("pending /shop = %d, want 1", got)
	}
	if len(u.pending) != 2 {
		t.Errorf("%d pending keys, want 2", len(u.pending))
	}
	if len(u.seen) != 1 || len(u.pendingSeen) != 1 {
		t.Errorf("Seen twice left %d seen players and %d pending rows, want one of each",
			len(u.seen), len(u.pendingSeen))
	}
	if got := u.pendingSeen; len(got) == 1 && (got[0].PlayerID != "42" || !got[0].Day.Equal(u.day)) {
		t.Errorf("pending player day = %+v, want 42 on %v", got[0], u.day)
	}
}

// TestUsageFlushUpserts runs against TEST_DATABASE_URL: two flushes of two
// counts each land in one usage_counts row of 4, the pending state drains,
// and a Seen once writes one player_days row.
func TestUsageFlushUpserts(t *testing.T) {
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
	db, err := ant.Wrap[models.DB](postgres.Dialect, stdlib.OpenDBFromPool(pool))
	if err != nil {
		t.Fatal(err)
	}

	name := "flush-upsert"
	t.Cleanup(func() {
		cctx := context.Background()
		_, _ = db.UsageCounts.Where(
			ant.Eq(&models.UsageCounts.Kind, "command"),
			ant.Eq(&models.UsageCounts.Name, name),
		).Delete(cctx)
		_, _ = db.PlayerDays.Where(ant.Eq(&models.PlayerDays.PlayerID, "flush-seen")).Delete(cctx)
	})

	u := NewUsage(db)
	u.Count("command", name)
	u.Count("command", name)
	if err := u.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	u.Count("command", name)
	u.Count("command", name)
	if err := u.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	rows, err := db.UsageCounts.Where(
		ant.Eq(&models.UsageCounts.Kind, "command"),
		ant.Eq(&models.UsageCounts.Name, name),
	).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("two flushes of 2 counts = %d rows, want 1", len(rows))
	}
	if rows[0].Count != 4 {
		t.Errorf("upserted count = %d, want 4 (2 + 2)", rows[0].Count)
	}
	if len(u.pending) != 0 || len(u.pendingSeen) != 0 {
		t.Errorf("flush left %d pending counts and %d pending rows, want none",
			len(u.pending), len(u.pendingSeen))
	}

	u.Seen("flush-seen")
	if err := u.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	days, err := db.PlayerDays.Where(ant.Eq(&models.PlayerDays.PlayerID, "flush-seen")).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0].PlayerID != "flush-seen" {
		t.Fatalf("one Seen = %d player_days rows, want 1 for flush-seen", len(days))
	}
	if !days[0].Day.Equal(u.day) {
		t.Errorf("player day = %v, want %v", days[0].Day, u.day)
	}
}

// TestUsageFlushKeepsPendingOnFailure runs against TEST_DATABASE_URL: a
// flush that fails keeps every count and player day it did not write, and a
// later flush against a healthy database writes them.
func TestUsageFlushKeepsPendingOnFailure(t *testing.T) {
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
	db, err := ant.Wrap[models.DB](postgres.Dialect, stdlib.OpenDBFromPool(pool))
	if err != nil {
		t.Fatal(err)
	}

	name := "flush-retry"
	t.Cleanup(func() {
		cctx := context.Background()
		_, _ = db.UsageCounts.Where(
			ant.Eq(&models.UsageCounts.Kind, "command"),
			ant.Eq(&models.UsageCounts.Name, name),
		).Delete(cctx)
		_, _ = db.PlayerDays.Where(ant.Eq(&models.PlayerDays.PlayerID, "flush-retry")).Delete(cctx)
	})

	// A closed database fails every statement, without touching the network.
	closed, err := ant.Wrap[models.DB](postgres.Dialect, closedDB(t, dsn))
	if err != nil {
		t.Fatal(err)
	}

	u := NewUsage(closed)
	u.Count("command", name)
	u.Count("command", name)
	u.Seen("flush-retry")
	if err := u.Flush(ctx); err == nil {
		t.Fatal("a flush against a closed database must fail")
	}
	if len(u.pending) != 1 || u.pending[usageKey{day: u.day, kind: "command", name: name}] != 2 {
		t.Fatalf("the failed flush lost the pending counts: %v", u.pending)
	}
	if len(u.pendingSeen) != 1 || u.pendingSeen[0].PlayerID != "flush-retry" {
		t.Fatalf("the failed flush lost the pending player day: %+v", u.pendingSeen)
	}

	// A later flush against a healthy database writes what was kept.
	u.db = db
	if err := u.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := db.UsageCounts.Where(
		ant.Eq(&models.UsageCounts.Kind, "command"),
		ant.Eq(&models.UsageCounts.Name, name),
	).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Count != 2 {
		t.Fatalf("the retried flush left %d rows (first count %d), want 1 row of 2", len(rows), rows[0].Count)
	}
	days, err := db.PlayerDays.Where(ant.Eq(&models.PlayerDays.PlayerID, "flush-retry")).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 {
		t.Fatalf("the retried flush left %d player_days rows, want 1", len(days))
	}
}

// TestUsageRunFlushesOnCancel runs against TEST_DATABASE_URL: Run flushes
// what is pending when its context ends, and Wait returns once it has.
func TestUsageRunFlushesOnCancel(t *testing.T) {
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
	db, err := ant.Wrap[models.DB](postgres.Dialect, stdlib.OpenDBFromPool(pool))
	if err != nil {
		t.Fatal(err)
	}

	name := "run-cancel"
	t.Cleanup(func() {
		_, _ = db.UsageCounts.Where(
			ant.Eq(&models.UsageCounts.Kind, "command"),
			ant.Eq(&models.UsageCounts.Name, name),
		).Delete(context.Background())
	})

	u := NewUsage(db)
	u.Count("command", name)

	runCtx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		u.Run(runCtx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after its context was canceled")
	}
	u.Wait()

	rows, err := db.UsageCounts.Where(
		ant.Eq(&models.UsageCounts.Kind, "command"),
		ant.Eq(&models.UsageCounts.Name, name),
	).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Count != 1 {
		t.Fatalf("the final flush left %d rows (first count %d), want 1 row of 1", len(rows), rows[0].Count)
	}
}

// closedDB opens a database and closes it again: every statement on it
// fails immediately.
func closedDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	return sqlDB
}
