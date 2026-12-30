package stars

import (
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens a disposable database: TEST_DATABASE_URL=postgres://...
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// newPlayer inserts a player, with a star row unless bare, the way /begin
// leaves one. Its rows are removed when the test ends.
func newPlayer(t *testing.T, db *models.DB, bare bool) string {
	t.Helper()

	id := uuid.NewString()
	if err := db.Players.Insert(t.Context(), &models.Player{ID: id}); err != nil {
		t.Fatal(err)
	}
	if !bare {
		if err := db.GithubStars.Insert(t.Context(), &models.GithubStar{PlayerID: id}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx := t.Context()
		_, _ = db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
	})
	return id
}

func rewardBoxes(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()

	n, err := db.LootBoxes.Where(
		ant.Eq(&models.LootBoxes.PlayerID, playerID),
		ant.Eq(&models.LootBoxes.Type, Reward),
	).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestClaimPaysOnce(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db, false)
	account := uuid.NewString()
	now := time.Now()

	if err := Claim(t.Context(), db, player, account, now); err != nil {
		t.Fatal(err)
	}
	if err := Claim(t.Context(), db, player, account, now); !errors.Is(err, ErrAlreadyClaimed) {
		t.Fatalf("second claim: %v, want ErrAlreadyClaimed", err)
	}
	if n := rewardBoxes(t, db, player); n != 1 {
		t.Fatalf("%d reward boxes, want 1", n)
	}

	star, err := db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, player)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !star.HasStarred || star.RewardedAt == nil || star.GithubUserID == nil || *star.GithubUserID != account {
		t.Fatalf("star row %+v, want starred and rewarded by %s", star, account)
	}

	n, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, player),
		ant.Eq(&models.Events.Kind, string(ledger.KindBoxGiven)),
		ant.Eq(&models.Events.Source, string(ledger.SourceStar)),
	).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d box.given star events, want 1", n)
	}
}

// One GitHub account pays one player: a second player verifying with it
// gets nothing, and keeps their row unverified.
func TestClaimOneAccountOnePlayer(t *testing.T) {
	db := testDB(t)
	first, second := newPlayer(t, db, false), newPlayer(t, db, false)
	account := uuid.NewString()

	if err := Claim(t.Context(), db, first, account, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := Claim(t.Context(), db, second, account, time.Now()); !errors.Is(err, ErrAccountUsed) {
		t.Fatalf("claim with a used account: %v, want ErrAccountUsed", err)
	}
	if n := rewardBoxes(t, db, second); n != 0 {
		t.Fatalf("second player got %d reward boxes, want 0", n)
	}
	star, err := db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, second)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if star.HasStarred || star.RewardedAt != nil || star.GithubUserID != nil {
		t.Fatalf("second player's row changed: %+v", star)
	}
}

// A player without a star row (from before /begin made one) is paid too.
func TestClaimWithoutARow(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db, true)

	if err := Claim(t.Context(), db, player, uuid.NewString(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := rewardBoxes(t, db, player); n != 1 {
		t.Fatalf("%d reward boxes, want 1", n)
	}
}

// A star verified before the reward existed is paid once, with the account
// already on the row.
func TestClaimPendingStar(t *testing.T) {
	db := testDB(t)
	player := newPlayer(t, db, true)
	account := uuid.NewString()
	if err := db.GithubStars.Insert(t.Context(), &models.GithubStar{PlayerID: player, GithubUserID: &account, HasStarred: true}); err != nil {
		t.Fatal(err)
	}

	star, err := db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, player)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, ok := Pending(star)
	if !ok || got != account {
		t.Fatalf("Pending = %q, %v; want %q, true", got, ok, account)
	}
	if err := Claim(t.Context(), db, player, got, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := rewardBoxes(t, db, player); n != 1 {
		t.Fatalf("%d reward boxes, want 1", n)
	}
}

// Racing claims, for one player and across players on one account, pay
// exactly one box.
func TestClaimRaces(t *testing.T) {
	db := testDB(t)
	account := uuid.NewString()
	players := []string{newPlayer(t, db, false), newPlayer(t, db, false), newPlayer(t, db, false)}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		paid int
	)
	for range 4 {
		for _, p := range players {
			wg.Go(func() {
				err := Claim(t.Context(), db, p, account, time.Now())
				switch {
				case err == nil:
					mu.Lock()
					paid++
					mu.Unlock()
				case errors.Is(err, ErrAlreadyClaimed), errors.Is(err, ErrAccountUsed):
				default:
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()

	var boxes int64
	for _, p := range players {
		boxes += rewardBoxes(t, db, p)
	}
	if paid != 1 || boxes != 1 {
		t.Fatalf("%d claims paid, %d reward boxes; want 1 and 1", paid, boxes)
	}
}
