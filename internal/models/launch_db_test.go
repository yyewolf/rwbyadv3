package models

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// TestClearLaunchIntents: a state launch drops a pending trade intent and
// spends a pending box landing, but keeps the box row for announcements.
func TestClearLaunchIntents(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Closed last: cleanups run in reverse, so the row deletes below still
	// have the pool.
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := ant.Wrap[DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	playerID := "clear-launch-intents"
	drop := func() {
		ctx := context.Background()
		_, _ = db.TradeIntents.Where(ant.Eq(&TradeIntents.PlayerID, playerID)).Delete(ctx)
		_, _ = db.BoxIntents.Where(ant.Eq(&BoxIntents.PlayerID, playerID)).Delete(ctx)
	}
	drop()
	t.Cleanup(drop)
	now := time.Now()
	if err := db.TradeIntents.Insert(ctx, &TradeIntent{PlayerID: playerID, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := db.BoxIntents.Insert(ctx, &BoxIntent{PlayerID: playerID, ChannelID: "chan-1", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	if err := db.ClearLaunchIntents(ctx, playerID); err != nil {
		t.Fatal(err)
	}

	n, err := db.TradeIntents.Where(ant.Eq(&TradeIntents.PlayerID, playerID)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("trade intents = %d, want 0", n)
	}
	box, err := db.BoxIntents.Where(ant.Eq(&BoxIntents.PlayerID, playerID)).First(ctx)
	if err != nil {
		t.Fatalf("box intent row gone: %v", err)
	}
	if !box.Landed || box.ChannelID != "chan-1" {
		t.Fatalf("box intent = landed %v channel %q, want landed true channel chan-1", box.Landed, box.ChannelID)
	}

	// Nothing pending is no error.
	if err := db.ClearLaunchIntents(ctx, "clear-launch-nobody"); err != nil {
		t.Fatal(err)
	}
}
