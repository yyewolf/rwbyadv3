package pulls

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB builds a scratch database of its own off TEST_DATABASE_URL, with
// every migration applied, and drops it when the test ends. It follows the
// pattern of internal/monitor's rollup tests.
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	scratch := fmt.Sprintf("pulls_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+scratch); err != nil {
		_ = admin.Close(ctx)
		t.Fatal(err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parsing TEST_DATABASE_URL: %v", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		t.Fatalf("TEST_DATABASE_URL must be a URL-form DSN to swap the scratch database in, got %q", dsn)
	}
	u.Path = "/" + scratch
	scratchDSN := u.String()

	t.Cleanup(func() {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Logf("could not drop %s: %v", scratch, err)
			return
		}
		defer func() { _ = conn.Close(ctx) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch+" WITH (FORCE)"); err != nil {
			t.Logf("could not drop %s: %v", scratch, err)
		}
	})

	pool, err := pgxpool.New(ctx, scratchDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run last to first: the pool closes before the database drops.
	t.Cleanup(pool.Close)
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := ant.Wrap[models.DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	return db
}

// seedPull inserts one card.created event at an exact time. A nil data map
// leaves the jsonb empty, like an old or odd row with missing keys.
func seedPull(t *testing.T, ctx context.Context, db *models.DB, at time.Time, data map[string]any) {
	t.Helper()

	if data == nil {
		data = map[string]any{}
	}
	row := &models.Event{
		At:       at,
		Kind:     "card.created",
		Source:   "lootbox",
		PlayerID: "pulls-load",
		Data:     data,
	}
	if err := db.Events.Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
}

// TestLoadFromLedger: the feed's startup read counts the last 7 UTC days by
// rarity, keys the latest 24 pulls oldest first, picks today's best IV with
// the earliest of a tie, and keeps the last rarity 5. A pull the ledger
// wrote but whose data has no keys is counted, not fatal. Public at is the
// ledger time plus the loaded slack, and the next release continues the key
// counter.
func TestLoadFromLedger(t *testing.T) {
	useTestLibrary(t)
	db := testDB(t)
	ctx := t.Context()

	// The feed's clock is pinned, so "today" is exact.
	clock := &fakeClock{t: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}

	// 27 events: the wall holds the newest 24, the week counts all but the
	// one 7 days back.
	seedPull(t, ctx, db, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		map[string]any{"type": "test-ruby", "rarity": 0, "iv": 1})
	seedPull(t, ctx, db, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
		map[string]any{"type": "test-ruby", "rarity": 1, "iv": 2})
	for i := 3; i <= 22; i++ {
		seedPull(t, ctx, db, time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
			map[string]any{"type": "test-ruby", "rarity": 2, "iv": float64(i)})
	}
	seedPull(t, ctx, db, time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC),
		map[string]any{"type": "test-ruby", "rarity": 4, "iv": 50})
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC),
		map[string]any{"type": "test-ruby", "rarity": 5, "iv": 12})
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
		map[string]any{"type": "beowolf", "rarity": 3, "iv": 77.5})
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC),
		map[string]any{"type": "test-weiss", "rarity": 3, "iv": 77.5})
	// An old or odd row: no keys at all.
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 9, 45, 0, 0, time.UTC), nil)

	f := NewFeed(db, WithClock(clock.Now), WithDelay(constantDelay(5*time.Millisecond)))
	defer f.Stop()
	if err := f.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}

	snap, ch, cancel, err := f.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()

	if len(snap.Pulls) != 24 {
		t.Fatalf("the wall holds %d pulls, want 24", len(snap.Pulls))
	}
	// Newest first: the odd row leads, the oldest kept pull is iv 4.
	newest := snap.Pulls[0]
	if newest.Key != 24 || newest.CardType != "" || newest.IV != 0 {
		t.Errorf("newest pull = %+v, want the odd row with key 24", newest)
	}
	if want := time.Date(2026, 12, 18, 9, 45, 0, 0, time.UTC); newest.At != want {
		t.Errorf("odd row at %v, want the ledger time plus 15s, to the minute (%v)", newest.At, want)
	}
	oldest := snap.Pulls[23]
	if oldest.Key != 1 || oldest.IV != 4 {
		t.Errorf("oldest kept pull = %+v, want iv 4 with key 1", oldest)
	}
	// The collector among the loaded pulls carries its library name and
	// its wall key.
	if c := snap.Pulls[3]; c.Key != 21 || c.CardType != "test-ruby" || c.Name != "Ruby Rose" || c.Rarity != 5 || c.IV != 12 {
		t.Errorf("fourth newest pull = %+v, want the rarity 5 ruby with key 21", c)
	}

	s := snap.Stats
	if s.Today != 4 || s.Week != 26 {
		t.Errorf("today %d week %d, want 4 and 26", s.Today, s.Week)
	}
	if s.ByRarity != [6]int{0, 0, 0, 2, 0, 1} {
		t.Errorf("byRarity = %v, want the today split", s.ByRarity)
	}
	if s.BestToday == nil || s.BestToday.IV != 77.5 || s.BestToday.CardType != "beowolf" || !s.BestToday.Grimm {
		t.Errorf("bestToday = %+v, want the earlier beowolf tie", s.BestToday)
	}
	if s.LastCollector == nil || s.LastCollector.IV != 12 || s.LastCollector.Grimm || s.LastCollector.Key != 21 {
		t.Errorf("lastCollector = %+v, want the rarity 5 ruby with its wall key", s.LastCollector)
	}

	// The next release continues the key counter.
	f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0, IndividualValue: 1}})
	select {
	case m := <-ch:
		if len(m.Pulls) != 1 || m.Pulls[0].Key != 25 {
			t.Errorf("first release after Load = %+v, want key 25", m.Pulls)
		}
		if m.Stats.Today != 5 || m.Stats.Week != 27 {
			t.Errorf("after the release: today %d week %d, want 5 and 27", m.Stats.Today, m.Stats.Week)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no release after Load")
	}
}

// TestLoadKeysSidePanelPulls: a best or collector pull older than the
// latest 24 is not on the wall, but still carries its own key, so no two
// pulls on the page share one and the next release continues after them.
func TestLoadKeysSidePanelPulls(t *testing.T) {
	useTestLibrary(t)
	db := testDB(t)
	ctx := t.Context()

	clock := &fakeClock{t: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}

	// 28 events today, the collector and the day's best first, so neither
	// lands on the wall of 24.
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC),
		map[string]any{"type": "test-ruby", "rarity": 5, "iv": 10})
	seedPull(t, ctx, db, time.Date(2026, 12, 18, 8, 5, 0, 0, time.UTC),
		map[string]any{"type": "beowolf", "rarity": 3, "iv": 99})
	for i := 3; i <= 28; i++ {
		seedPull(t, ctx, db, time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
			map[string]any{"type": "test-ruby", "rarity": 0, "iv": float64(i)})
	}

	f := NewFeed(db, WithClock(clock.Now), WithDelay(constantDelay(5*time.Millisecond)))
	defer f.Stop()
	if err := f.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}

	snap, ch, cancel, err := f.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()

	if len(snap.Pulls) != 24 {
		t.Fatalf("the wall holds %d pulls, want 24", len(snap.Pulls))
	}
	s := snap.Stats
	if s.LastCollector == nil || s.LastCollector.Key == 0 {
		t.Errorf("lastCollector = %+v, want a real key", s.LastCollector)
	}
	if s.BestToday == nil || s.BestToday.Key == 0 {
		t.Errorf("bestToday = %+v, want a real key", s.BestToday)
	}
	if s.LastCollector.Key == s.BestToday.Key {
		t.Errorf("bestToday and lastCollector share key %d", s.LastCollector.Key)
	}
	for _, p := range snap.Pulls {
		if p.Key == s.LastCollector.Key || p.Key == s.BestToday.Key {
			t.Errorf("a wall pull shares key %d with a side panel pull", p.Key)
		}
	}

	// The next release continues after every loaded key.
	f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0, IndividualValue: 1}})
	select {
	case m := <-ch:
		if len(m.Pulls) != 1 || m.Pulls[0].Key != 27 {
			t.Errorf("first release after Load = %+v, want key 27", m.Pulls)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no release after Load")
	}
}

// TestLoadWithoutDatabase: a feed built without a database refuses to load
// instead of failing later.
func TestLoadWithoutDatabase(t *testing.T) {
	f := NewFeed(nil, WithClock(baseClock().Now), WithDelay(constantDelay(time.Second)))
	defer f.Stop()
	if err := f.Load(t.Context()); err == nil {
		t.Fatal("Load without a database succeeded")
	}
}
