package models

import (
	"errors"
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

// TestLoadPlayer exercises LoadPlayer against a disposable database:
// TEST_DATABASE_URL=postgres://...
func TestLoadPlayer(t *testing.T) {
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

	t.Run("loads the player with its github star", func(t *testing.T) {
		userID := snowflake.New(time.Now())

		player := NewPlayer(userID.String(), "load-player-test")
		if err := db.Players.Insert(ctx, player); err != nil {
			t.Fatal(err)
		}

		// The account id is unique per row and the shared test database keeps
		// rows from earlier runs, so it is derived from the player.
		star := &GithubStar{PlayerID: userID.String(), GithubUserID: new("load-" + userID.String()), HasStarred: true}
		if err := db.GithubStars.Insert(ctx, star); err != nil {
			t.Fatal(err)
		}

		got, err := db.LoadPlayer(ctx, userID, WithGithubStars)
		if err != nil {
			t.Fatal(err)
		}

		if got.ID != userID.String() {
			t.Fatalf("expected player %s, got %s", userID.String(), got.ID)
		}
		if got.GithubStar == nil || !got.GithubStar.HasStarred {
			t.Fatalf("expected the player's github star to be loaded with HasStarred=true, got %+v", got.GithubStar)
		}
	})

	t.Run("returns ErrNoPlayer when the player does not exist", func(t *testing.T) {
		_, err := db.LoadPlayer(ctx, 0, WithDaily)
		if !errors.Is(err, ErrNoPlayer) {
			t.Fatalf("expected ErrNoPlayer, got %v", err)
		}
	})
}
