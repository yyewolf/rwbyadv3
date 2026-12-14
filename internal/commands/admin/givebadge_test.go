package admin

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
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// giveBadgeNow pins the clock the grants happen at.
var giveBadgeNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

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

// giveBadgeTestPlayer inserts the player a badge goes to and removes it,
// with its badges, when the test ends.
func giveBadgeTestPlayer(t *testing.T, db *models.DB) *models.Player {
	t.Helper()
	ctx := t.Context()

	player := models.NewPlayer("1837465000000000001", "givebadge-test")
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, player.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, player.ID)).Delete(ctx)
	})

	return player
}

// TestBadgeChoices: the badge option offers the granted badges only, since
// earned badges come from play.
func TestBadgeChoices(t *testing.T) {
	choices := badgeChoices()
	if len(choices) == 0 {
		t.Fatal("no badge choices")
	}

	values := make([]string, 0, len(choices))
	for _, choice := range choices {
		values = append(values, choice.Value)

		badge, ok := badges.Get(choice.Value)
		if !ok {
			t.Errorf("choice %q is not in the registry", choice.Value)
			continue
		}
		if badge.Kind != badges.KindGranted {
			t.Errorf("choice %q is an earned badge; choices must list granted badges only", choice.Value)
		}
	}

	if !slices.Contains(values, "veteran") {
		t.Errorf("choices %v miss the veteran badge", values)
	}
}

// TestGiveBadgeRefuses: earned badges and ids the registry does not know
// are refused with a message, and nothing is written.
func TestGiveBadgeRefuses(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	cmd := &adminCommand{deps: &deps.Deps{DB: db}}
	player := giveBadgeTestPlayer(t, db)

	cases := []struct {
		name    string
		badgeID string
		wantMsg string
	}{
		{name: "an earned badge", badgeID: "team-rwby", wantMsg: "cannot be given"},
		{name: "an unknown badge", badgeID: "gone", wantMsg: "Unknown badge"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply, err := cmd.giveBadge(ctx, "111", player, tc.badgeID, giveBadgeNow)
			if err == nil {
				t.Fatalf("gave %s: reply %q", tc.badgeID, reply)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("refusal %q misses %q", err.Error(), tc.wantMsg)
			}
		})
	}

	rows, err := db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, player.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("the refused grants wrote %d badge rows", len(rows))
	}
}

// TestGiveBadgeAwardsGranted: giving a granted badge inserts the badge row
// at the given instant and answers with the badge's name.
func TestGiveBadgeAwardsGranted(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	cmd := &adminCommand{deps: &deps.Deps{DB: db}}
	player := giveBadgeTestPlayer(t, db)

	reply, err := cmd.giveBadge(ctx, "111", player, "veteran", giveBadgeNow)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "Veteran") {
		t.Errorf("reply %q does not name the badge", reply)
	}

	rows, err := db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, player.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].BadgeID != "veteran" {
		t.Fatalf("rows %v, want one veteran badge", rows)
	}
	if !rows[0].EarnedAt.Equal(giveBadgeNow) {
		t.Fatalf("earned at %v, want %v", rows[0].EarnedAt, giveBadgeNow)
	}
}
