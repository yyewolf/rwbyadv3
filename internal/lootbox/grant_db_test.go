package lootbox

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens the models over the disposable database TEST_DATABASE_URL
// points at, with the migrations applied.
func testDB(t *testing.T) *models.DB {
	t.Helper()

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

	return db
}

// grantTestCards is a hand-built library: ruby and weiss-schnee carry the
// Team RWBY set as two families, and ruby/summer shares ruby's family.
func grantTestCards() map[string]*cards.Card {
	ruby := &cards.Card{ID: "ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY"}}
	weiss := &cards.Card{ID: "weiss-schnee", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}}
	summer := &cards.Card{ID: "ruby/summer", Name: "Summer Rose", Categories: []string{"Team RWBY"}, Parent: ruby}
	return map[string]*cards.Card{
		"ruby":         ruby,
		"weiss-schnee": weiss,
		"ruby/summer":  summer,
	}
}

// TestGrantSpecialSet: granting a set box inserts a special row carrying
// the set, a card-only grant keeps the card, and a one-family set is
// refused with ErrSetTooSmall and inserts nothing.
func TestGrantSpecialSet(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	playerID := "grant-special-test"
	if err := db.Players.Insert(ctx, models.NewPlayer(playerID, "grant-test")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, playerID)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, playerID)).Delete(ctx)
	})

	cs := grantTestCards()

	t.Run("a set grant records the set", func(t *testing.T) {
		if err := GrantSpecial(ctx, db, ledger.SourceAdmin, playerID, "", "Team RWBY", cs); err != nil {
			t.Fatal(err)
		}

		boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(boxes) != 1 {
			t.Fatalf("%d boxes, want 1", len(boxes))
		}
		box := boxes[0]
		if box.Type != models.LootBoxSpecial {
			t.Fatalf("type = %q, want special", box.Type)
		}
		if box.SetID == nil || *box.SetID != "Team RWBY" {
			t.Fatalf("SetID = %v, want Team RWBY", box.SetID)
		}
		if box.CardTypeID != nil {
			t.Fatalf("CardTypeID = %v, want none", box.CardTypeID)
		}
	})

	t.Run("a card grant records the card", func(t *testing.T) {
		if err := GrantSpecial(ctx, db, ledger.SourceAdmin, playerID, "ruby", "", cs); err != nil {
			t.Fatal(err)
		}

		boxes, err := db.LootBoxes.
			Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).
			OrderBy(&models.LootBoxes.CreatedAt).
			All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		box := boxes[len(boxes)-1]
		if box.Type != models.LootBoxSpecial {
			t.Fatalf("type = %q, want special", box.Type)
		}
		if box.CardTypeID == nil || *box.CardTypeID != "ruby" {
			t.Fatalf("CardTypeID = %v, want ruby", box.CardTypeID)
		}
		if box.SetID != nil {
			t.Fatalf("SetID = %v, want none", box.SetID)
		}
	})

	t.Run("a one-family set is refused and inserts nothing", func(t *testing.T) {
		// ruby and ruby/summer share one family: the set has one character.
		before, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}

		err = GrantSpecial(ctx, db, ledger.SourceAdmin, playerID, "", "Solo", cs)
		if err == nil || err.Error() != ErrSetTooSmall.Error() {
			t.Fatalf("err = %v, want ErrSetTooSmall", err)
		}

		after, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("%d boxes after the refusal, want the same %d", after, before)
		}
	})
}

// TestSetsCountsFamilies pins the set census over the hand-built library:
// Team RWBY has two families (ruby, weiss-schnee), and a set carried only
// by members of one family counts once.
func TestSetsCountsFamilies(t *testing.T) {
	cs := grantTestCards()

	sets := Sets(cs)
	if got := sets["Team RWBY"]; got != 2 {
		t.Fatalf("Sets[Team RWBY] = %d, want 2", got)
	}

	one := map[string]*cards.Card{
		"ruby":        {ID: "ruby", Categories: []string{"Solo"}},
		"ruby/summer": {ID: "ruby/summer", Categories: []string{"Solo"}, Parent: cs["ruby"]},
	}
	if got := Sets(one)["Solo"]; got != 1 {
		t.Fatalf("Sets[Solo] = %d, want 1: the variant shares its base's family", got)
	}
}
