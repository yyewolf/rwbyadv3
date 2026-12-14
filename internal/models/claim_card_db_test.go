package models

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// TestClaimCard runs against TEST_DATABASE_URL: a card that changed hands, or
// is not available, is left alone and the caller's transaction rolls back.
func TestClaimCard(t *testing.T) {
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

	stamp := time.Now().UnixNano()
	mk := func(n int64) *Player {
		p := NewPlayer(strconv.FormatInt(stamp+n, 10), "claim-card-test")
		if err := db.Players.Insert(ctx, p); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ctx := context.Background()
			_, _ = db.Cards.Where(ant.Eq(&Cards.PlayerID, p.ID)).Delete(ctx)
			_, _ = db.Players.Where(ant.Eq(&Players.ID, p.ID)).Delete(ctx)
		})
		return p
	}
	a, b := mk(1), mk(2)

	cardType := &CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	mkCard := func(owner string, available bool) *Card {
		c := &Card{PlayerID: owner, CardType: "ruby", Available: available, Level: 10, IndividualValue: 50,
			Metadata: CardMetadata{Location: "inventory"}, OwnedAt: time.Now()}
		c.ExperiencePointsThreshold = c.GetNextLevelXP()
		if err := db.Cards.Insert(ctx, c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	t.Run("claims an available card of the player", func(t *testing.T) {
		c := mkCard(a.ID, true)
		if err := db.ClaimCard(ctx, c.ID, a.ID, ant.Set(&Cards.Available, false)); err != nil {
			t.Fatal(err)
		}
		got, _ := db.Cards.Find(ctx, c.ID)
		if got.Available {
			t.Fatal("card should be unavailable")
		}
	})

	t.Run("a card that changed hands is untouched and the tx rolls back", func(t *testing.T) {
		c := mkCard(b.ID, true) // traded to b since a loaded it
		marker := mkCard(a.ID, true)
		err := db.Tx(ctx, func(tx *DB) error {
			if err := tx.UpdateCard(ctx, marker.ID, ant.Set(&Cards.Level, 99)); err != nil {
				return err
			}
			return tx.ClaimCard(ctx, c.ID, a.ID, ant.Set(&Cards.Available, false))
		})
		if !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		got, _ := db.Cards.Find(ctx, c.ID)
		if !got.Available || got.PlayerID != b.ID {
			t.Fatalf("card was written: %+v", got)
		}
		m, _ := db.Cards.Find(ctx, marker.ID)
		if m.Level != 10 {
			t.Fatalf("earlier write survived rollback: level %d", m.Level)
		}
	})

	t.Run("an unavailable card is untouched", func(t *testing.T) {
		c := mkCard(a.ID, false)
		err := db.ClaimCard(ctx, c.ID, a.ID, ant.Set(&Cards.Level, 99))
		if !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		got, _ := db.Cards.Find(ctx, c.ID)
		if got.Level != 10 {
			t.Fatalf("level = %d", got.Level)
		}
	})
}
