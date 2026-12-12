package models

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// TestStdlibUUIDRoundTrip proves the standard library's uuid.UUID survives an
// insert and a read: it implements neither driver.Valuer nor sql.Scanner, so
// this pins the pgx and ant wrapping the columns rely on.
// TEST_DATABASE_URL=postgres://...
func TestStdlibUUIDRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := ant.Wrap[DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	// Fresh ids each run, so the test may share a database with the others.
	player := NewPlayer(snowflake.New(time.Now()).String(), "stdlib-uuid-test")
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}

	cardType := &CardType{ID: player.ID, Name: "Stdlib UUID Test", SCategories: "test"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	card := &Card{PlayerID: player.ID, CardType: cardType.ID}
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatalf("insert card: %v", err)
	}

	got, err := db.Cards.Where(ant.Eq(&Cards.ID, card.ID)).Single(ctx)
	if err != nil {
		t.Fatalf("read card: %v", err)
	}
	if got.ID != card.ID {
		t.Fatalf("expected %s, got %s", card.ID, got.ID)
	}

	// A pointer to a uuid, as players.selected_card_id is nullable.
	if err := db.UpdatePlayer(ctx, player.ID, ant.Set(&Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatalf("update selected card: %v", err)
	}

	gotPlayer, err := db.Players.Where(ant.Eq(&Players.ID, player.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if gotPlayer.SelectedCardID == nil || *gotPlayer.SelectedCardID != card.ID {
		t.Fatalf("expected selected card %s, got %v", card.ID, gotPlayer.SelectedCardID)
	}
}
