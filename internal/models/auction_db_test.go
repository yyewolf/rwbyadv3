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

// TestAuctionGuildIDRoundTrip runs against TEST_DATABASE_URL: an auction
// remembers the server it was started from, and a DM-started one keeps nil.
// There is no /auctions add DB test to extend yet.
func TestAuctionGuildIDRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	// The pool closes in cleanup, after the row cleanup below it: a defer
	// would close it before the cleanups run and their deletes would all
	// fail against a closed pool.
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := ant.Wrap[DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	playerID := "auction-guild-test"
	player := NewPlayer(playerID, "auction-guild-test")
	// The cleanup is registered before the insert: a leftover from an
	// earlier run makes the insert fail, and a cleanup registered after a
	// failing t.Fatal would never be set, keeping the row forever.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Auctions.Where(ant.Eq(&Auctions.PlayerID, playerID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&Cards.PlayerID, playerID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&Players.ID, playerID)).Delete(ctx)
	})
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}

	cardType := &CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	card := &Card{PlayerID: playerID, CardType: "ruby", Available: false, Level: 10,
		Metadata: CardMetadata{Location: "auctions"}, OwnedAt: time.Now()}
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}

	guild := "987654321098765432"

	t.Run("a guild auction keeps its guild", func(t *testing.T) {
		auction := &Auction{PlayerID: playerID, CardID: card.ID, EndsAt: time.Now().Add(time.Hour), GuildID: &guild}
		if err := db.Auctions.Insert(ctx, auction); err != nil {
			t.Fatal(err)
		}

		got, err := db.Auctions.Find(ctx, auction.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.GuildID == nil || *got.GuildID != guild {
			t.Fatalf("GuildID = %v, want %s", got.GuildID, guild)
		}
	})

	t.Run("a DM auction has no guild", func(t *testing.T) {
		auction := &Auction{PlayerID: playerID, CardID: card.ID, EndsAt: time.Now().Add(time.Hour)}
		if err := db.Auctions.Insert(ctx, auction); err != nil {
			t.Fatal(err)
		}

		got, err := db.Auctions.Find(ctx, auction.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.GuildID != nil {
			t.Fatalf("GuildID = %s, want nil", *got.GuildID)
		}
	})
}
