package badges

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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

// badgeNow pins the clock the tests award at.
var badgeNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// collectTestCards is a hand-built library: four families carry Team RWBY,
// and team-rwby is the only earned badge they can complete.
func collectTestCards() map[string]*cards.Card {
	ruby := &cards.Card{ID: "ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY"}}
	weiss := &cards.Card{ID: "weiss-schnee", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}}
	blake := &cards.Card{ID: "blake-belladonna", Name: "Blake Belladonna", Categories: []string{"Team RWBY"}}
	yang := &cards.Card{ID: "yang-xiao-long", Name: "Yang Xiao Long", Categories: []string{"Team RWBY"}}
	summer := &cards.Card{ID: "ruby/summer", Name: "Summer Rose", Categories: []string{"Team RWBY", "Summer"}, Parent: ruby}
	return map[string]*cards.Card{
		"ruby":             ruby,
		"weiss-schnee":     weiss,
		"blake-belladonna": blake,
		"yang-xiao-long":   yang,
		"ruby/summer":      summer,
	}
}

// badgeTestPlayer inserts a player, seeding its card type rows, and removes
// it, its cards and its badges when the test ends.
func badgeTestPlayer(t *testing.T, db *models.DB, id string) {
	t.Helper()
	ctx := t.Context()

	for cardType, c := range collectTestCards() {
		row := &models.CardType{
			ID:          cardType,
			Name:        c.Name,
			SCategories: strings.ToLower(strings.Join(c.Categories, ";")),
		}
		if _, err := db.CardTypes.Upsert(ctx, row, ant.OnConflict(&models.CardTypes.ID)); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Players.Insert(ctx, models.NewPlayer(id, "badges-db-test")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
}

// giveCard inserts one card of the given type for the player.
func giveCard(t *testing.T, db *models.DB, playerID, cardType string) {
	t.Helper()

	card := &models.Card{
		PlayerID:  playerID,
		CardType:  cardType,
		Available: true,
		Level:     1,
		Metadata:  models.CardMetadata{Location: "inventory"},
		OwnedAt:   badgeNow,
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(t.Context(), card); err != nil {
		t.Fatal(err)
	}
}

// TestAwardTwice: the first award earns the badge, the second is a no-op,
// and exactly one row exists.
func TestAwardTwice(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	badgeTestPlayer(t, db, "badge-twice")

	first, err := Award(ctx, db, ledger.SourceOpening, "badge-twice", "veteran", badgeNow)
	if err != nil {
		t.Fatal(err)
	}
	if !first {
		t.Fatal("first award was not new")
	}

	second, err := Award(ctx, db, ledger.SourceOpening, "badge-twice", "veteran", badgeNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second {
		t.Fatal("second award reported a new badge")
	}

	rows, err := db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, "badge-twice")).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("%d badge rows, want 1", len(rows))
	}
	if !rows[0].EarnedAt.Equal(badgeNow) {
		t.Fatalf("earned at %v, want the first award's %v", rows[0].EarnedAt, badgeNow)
	}
}

// TestCheckCollectionsAwardsOnce: completing Team RWBY earns its badge once;
// checking again earns nothing more.
func TestCheckCollectionsAwardsOnce(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	cs := collectTestCards()

	badgeTestPlayer(t, db, "badge-collect")
	for _, cardType := range []string{"ruby", "weiss-schnee", "blake-belladonna", "yang-xiao-long"} {
		giveCard(t, db, "badge-collect", cardType)
	}

	got, err := CheckCollections(ctx, db, ledger.SourceOpening, "badge-collect", cs, badgeNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "team-rwby" {
		t.Fatalf("first check: %v, want [team-rwby]", got)
	}

	again, err := CheckCollections(ctx, db, ledger.SourceOpening, "badge-collect", cs, badgeNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("second check: %v, want none", again)
	}
}

// TestBadgesStayAfterCardLoss: losing a card never removes a badge.
func TestBadgesStayAfterCardLoss(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	cs := collectTestCards()

	badgeTestPlayer(t, db, "badge-stays")
	for _, cardType := range []string{"ruby", "weiss-schnee", "blake-belladonna", "yang-xiao-long"} {
		giveCard(t, db, "badge-stays", cardType)
	}
	if _, err := CheckCollections(ctx, db, ledger.SourceOpening, "badge-stays", cs, badgeNow); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Cards.Where(ant.Eq(&models.Cards.PlayerID, "badge-stays"), ant.Eq(&models.Cards.CardType, "ruby")).Delete(ctx); err != nil {
		t.Fatal(err)
	}

	held, err := ForPlayer(ctx, db, "badge-stays")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(held, func(e Earned) bool { return e.ID == "team-rwby" }) {
		t.Fatalf("after losing a card: %v, want team-rwby still held", held)
	}
}

// TestForPlayerSkipsUnknown: a badge row whose id the registry no longer
// knows is skipped on display, not an error.
func TestForPlayerSkipsUnknown(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	badgeTestPlayer(t, db, "badge-unknown")
	if err := db.PlayerBadges.Insert(ctx, &models.PlayerBadge{
		PlayerID: "badge-unknown",
		BadgeID:  "gone",
		EarnedAt: badgeNow,
	}); err != nil {
		t.Fatal(err)
	}

	held, err := ForPlayer(ctx, db, "badge-unknown")
	if err != nil {
		t.Fatalf("ForPlayer errored on an unknown badge id: %v", err)
	}
	if slices.ContainsFunc(held, func(e Earned) bool { return e.ID == "gone" }) {
		t.Fatal("the unknown badge id was listed")
	}
}
