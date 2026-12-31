package admin

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestGiftReachesAPlayerOnce covers what the gift job does per player. The
// job itself never runs here: it would pay everybody in the shared database.
func TestGiftReachesAPlayerOnce(t *testing.T) {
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
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	before := time.Now().Add(-time.Minute)
	id := fmt.Sprintf("%d7", time.Now().UnixNano())
	player := models.NewPlayer(id, "gifted")
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerDays.Where(ant.Eq(&models.PlayerDays.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})

	s := New(Deps{DB: db})
	for _, g := range []Gift{
		{ID: uuid.New(), What: "liens", Amount: 50},
		{ID: uuid.New(), What: "dust", Amount: 5},
		{ID: uuid.New(), What: "boxes", Amount: 2, Box: models.LootBoxRare},
		{ID: uuid.New(), What: "boxes", Amount: 1, Box: models.LootBoxSpecial},
	} {
		for try, want := range []bool{true, false} {
			if given, err := s.giveOne(ctx, g, id); err != nil || given != want {
				t.Errorf("%s, try %d = %v, %v, want %v", g, try+1, given, err, want)
			}
		}
	}
	got, err := db.Players.Find(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Liens != player.Liens+50 || got.Dust != 5 || boxes != 3 {
		t.Errorf("liens %d, dust %d, %d boxes: want each gift once", got.Liens, got.Dust, boxes)
	}
	if given, err := s.giveOne(ctx, Gift{ID: uuid.New(), What: "liens", Amount: 1}, "404"); err != nil || given {
		t.Errorf("an erased player = %v, %v, want nothing", given, err)
	}

	reached := func(at time.Time, days int) bool {
		t.Helper()
		ids, err := s.Recipients(ctx, at, days)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, id)
	}
	now := time.Now().Add(time.Second)
	if !reached(now, 0) {
		t.Error("everyone leaves the player out")
	}
	if reached(before, 0) {
		t.Error("a player who began after the gift gets it")
	}
	if reached(now, 7) {
		t.Error("a player who never played counts as active")
	}
	if err := db.PlayerDays.Insert(ctx, &models.PlayerDay{Day: now.UTC().AddDate(0, 0, -3), PlayerID: id}); err != nil {
		t.Fatal(err)
	}
	if !reached(now, 7) || reached(now, 2) {
		t.Error("a player seen 3 days ago is active over 7 days, not over 2")
	}
}
