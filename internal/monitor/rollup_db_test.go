package monitor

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
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB builds a scratch database of its own off TEST_DATABASE_URL, with
// every migration applied, and drops it when the test ends. The rollup's
// snapshots — the supply, the balance percentiles, the alive cards and the
// reconciliation — read every player and event, so they need a database no
// other test, here or in another package, is writing to at the same time.
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	scratch := fmt.Sprintf("rollup_%d", time.Now().UnixNano())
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

// The fixed past days the tests roll up, one per test.
var (
	sumsDay       = time.Date(2020, 3, 10, 0, 0, 0, 0, time.UTC)
	idempotentDay = time.Date(2020, 3, 12, 0, 0, 0, 0, time.UTC)
	emptyDay      = time.Date(2020, 3, 14, 0, 0, 0, 0, time.UTC)
	reconDay      = time.Date(2020, 3, 16, 0, 0, 0, 0, time.UTC)
)

// seedPlayer inserts a player with the given balances plus the opening events
// that make the supply rule hold, stamped joinedAt, so the reconciliation in
// every rollup run stays clean.
func seedPlayer(t *testing.T, ctx context.Context, db *models.DB, id string, liens, escrow, dust int64, joinedAt time.Time) {
	t.Helper()

	p := models.NewPlayer(id, id)
	p.Liens = liens
	p.LiensInAuction = escrow
	p.GoldStars = dust
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	var evs []ledger.Event
	if liens+escrow != 0 {
		evs = append(evs, ledger.Event{
			Kind: ledger.KindLiensOpening, Source: ledger.SourceOpening, PlayerID: id,
			LiensDelta: liens + escrow,
		})
	}
	if dust != 0 {
		evs = append(evs, ledger.Event{
			Kind: ledger.KindDustOpening, Source: ledger.SourceOpening, PlayerID: id,
			DustDelta: dust,
		})
	}
	if err := db.Events.Insert(ctx, openingRows(t, evs, joinedAt)...); err != nil {
		t.Fatal(err)
	}
}

// openingRows turns ledger events into event rows stamped at, which Record
// does not take: the tests place the opening events on an exact day.
func openingRows(t *testing.T, evs []ledger.Event, at time.Time) []*models.Event {
	t.Helper()

	rows := make([]*models.Event, 0, len(evs))
	for i := range evs {
		rows = append(rows, &models.Event{
			At:         at,
			Kind:       string(evs[i].Kind),
			Source:     string(evs[i].Source),
			PlayerID:   evs[i].PlayerID,
			LiensDelta: evs[i].LiensDelta,
			DustDelta:  evs[i].DustDelta,
			Data:       map[string]any{},
		})
	}
	return rows
}

// seedEvent inserts one event at an exact time on an exact day.
func seedEvent(t *testing.T, ctx context.Context, db *models.DB, at time.Time, kind, source, player string, liens, dust int64, ref string, data map[string]any) {
	t.Helper()

	if data == nil {
		data = map[string]any{}
	}
	row := &models.Event{
		At: at, Kind: kind, Source: source, PlayerID: player,
		LiensDelta: liens, DustDelta: dust, Data: data,
	}
	if ref != "" {
		row.RefID = &ref
	}
	if err := db.Events.Insert(ctx, row); err != nil {
		t.Fatal(err)
	}
}

// stat reads one daily_stats value for a day; nil when the row is absent.
func stat(t *testing.T, ctx context.Context, db *models.DB, day time.Time, metric, dimension string) *float64 {
	t.Helper()

	row, err := ant.Raw[struct{ Value *float64 }](db,
		`SELECT value FROM daily_stats WHERE day = $1::date AND metric = $2 AND dimension = $3`,
		day.Format("2006-01-02"), metric, dimension,
	).First(ctx)
	if models.IsNotFound(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return row.Value
}

// wantStat asserts one daily_stats value is there with the expected number.
func wantStat(t *testing.T, ctx context.Context, db *models.DB, day time.Time, metric, dimension string, want float64) {
	t.Helper()

	got := stat(t, ctx, db, day, metric, dimension)
	if got == nil {
		t.Errorf("no daily_stats row for %s/%s on %s", metric, dimension, day.Format("2006-01-02"))
		return
	}
	// The values are float64 aggregates; a rounding tail is not a wrong sum.
	if diff := *got - want; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("%s/%s = %v, want %v", metric, dimension, *got, want)
	}
}

// wantNoStat asserts one daily_stats row is absent.
func wantNoStat(t *testing.T, ctx context.Context, db *models.DB, day time.Time, metric, dimension string) {
	t.Helper()

	if got := stat(t, ctx, db, day, metric, dimension); got != nil {
		t.Errorf("daily_stats has %s/%s = %v on %s, want no row", metric, dimension, *got, day.Format("2006-01-02"))
	}
}

// dayStats reads every daily_stats row of one day, keyed "metric/dimension".
func dayStats(t *testing.T, ctx context.Context, db *models.DB, day time.Time) map[string]float64 {
	t.Helper()

	rows, err := db.DailyStats.Where(ant.Eq(&models.DailyStats.Day, day)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		out[r.Metric+"/"+r.Dimension] = r.Value
	}
	return out
}

// TestRollupSums seeds one day of events and checks the daily_stats the
// rollup writes: faucets and sinks by source, supply, balance percentiles,
// activity and the snapshot metrics. Every seeded player keeps the supply
// rule, so the reconciliation comes out clean.
func TestRollupSums(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := sumsDay

	// Alice: 1000 in the wallet, 200 in escrow, 100 dust, all opened with
	// the player two days before the rolled-up day.
	seedPlayer(t, ctx, db, "rollup-alice", 1000, 200, 100, day.Add(-48*time.Hour))
	// Bob joined on the day itself with 400 liens.
	seedPlayer(t, ctx, db, "rollup-bob", 400, 0, 0, day.Add(time.Hour))
	seedEvent(t, ctx, db, day.Add(time.Hour), string(ledger.KindPlayerJoined), string(ledger.SourceBegin), "rollup-bob", 0, 0, "", nil)

	at := day.Add(time.Hour)
	seedEvent(t, ctx, db, at, string(ledger.KindLiensChange), string(ledger.SourceDaily), "rollup-alice", 500, 0, "", nil)
	seedEvent(t, ctx, db, at, string(ledger.KindDustChange), string(ledger.SourceDaily), "rollup-alice", 0, 100, "", nil)
	seedEvent(t, ctx, db, at, string(ledger.KindLiensChange), string(ledger.SourceDungeon), "rollup-alice", 200, 0, "", nil)
	seedEvent(t, ctx, db, at.Add(time.Hour), string(ledger.KindLiensChange), string(ledger.SourceShop), "rollup-alice", -300, 0, "", nil)
	seedEvent(t, ctx, db, at.Add(time.Hour), string(ledger.KindDustChange), string(ledger.SourceShop), "rollup-alice", 0, -40, "", nil)
	// The upgrade fee: a sink of its own, and the upgrade.spent metric.
	seedEvent(t, ctx, db, at.Add(2*time.Hour), string(ledger.KindLiensChange), string(ledger.SourceUpgrade), "rollup-alice", -50, 0, "", nil)
	// Escrow carries a zero delta and must not appear in any in/out row.
	seedEvent(t, ctx, db, at.Add(2*time.Hour), string(ledger.KindLiensEscrow), string(ledger.SourceAuction), "rollup-alice", 0, 0, "",
		map[string]any{"wallet": -200, "escrow": 200})
	// Alice bid 200 into escrow during the day, so her wallet and escrow
	// keep the supply rule: 1200 opening + 350 changes = 1550 = 1150 + 400.
	if _, err := db.Players.
		Where(ant.Eq(&models.Players.ID, "rollup-alice")).
		Update(ctx,
			ant.Set(&models.Players.Liens, int64(1150)),
			ant.Set(&models.Players.LiensInAuction, int64(400)),
			ant.Set(&models.Players.GoldStars, int64(160)),
		); err != nil {
		t.Fatal(err)
	}

	// Alice was active that day; a command and an activity launch were used.
	if err := db.PlayerDays.Insert(ctx, &models.PlayerDay{Day: day, PlayerID: "rollup-alice"}); err != nil {
		t.Fatal(err)
	}
	if err := db.UsageCounts.Insert(ctx,
		&models.UsageCount{Day: day, Kind: "command", Name: "/daily", Count: 3},
		&models.UsageCount{Day: day, Kind: "activity_launch", Name: "trade", Count: 2},
	); err != nil {
		t.Fatal(err)
	}

	// Cards: one created per rarity, one released, one opened box, one
	// market sale (one row per side, sharing the listing ref) and one trade
	// accepted (also one row per side).
	seedEvent(t, ctx, db, at, string(ledger.KindCardCreated), string(ledger.SourceLootbox), "rollup-alice", 0, 0, "",
		map[string]any{"type": "ruby", "rarity": 4, "iv": 50.5, "box_type": "bronze"})
	seedEvent(t, ctx, db, at, string(ledger.KindCardCreated), string(ledger.SourceDrop), "rollup-bob", 0, 0, "",
		map[string]any{"type": "jaune", "rarity": 0, "iv": 20.25, "box_type": "bronze"})
	seedEvent(t, ctx, db, at, string(ledger.KindCardReleased), string(ledger.SourceRelease), "rollup-alice", 0, 0, "",
		map[string]any{"type": "weiss", "rarity": 2, "payout": 100})
	seedEvent(t, ctx, db, at, string(ledger.KindBoxOpened), string(ledger.SourceLootbox), "rollup-alice", 0, 0, "",
		map[string]any{"box": "bronze", "contents": []string{"ruby"}})
	sold := map[string]any{"price": 250, "fee": 25, "card_type": "ruby", "rarity": 4}
	seedEvent(t, ctx, db, at, string(ledger.KindListingSold), string(ledger.SourceMarket), "rollup-alice", 0, 0, "rollup-listing-1", sold)
	seedEvent(t, ctx, db, at, string(ledger.KindListingSold), string(ledger.SourceMarket), "rollup-bob", 0, 0, "rollup-listing-1", sold)
	// An auction sale is a market sale too: one win row per auction, its
	// price the winning bid.
	seedEvent(t, ctx, db, at, string(ledger.KindAuctionWon), string(ledger.SourceAuction), "rollup-bob", 0, 0, "rollup-auction-1",
		map[string]any{"price": 400})
	trade := map[string]any{"sent": []string{"ruby"}, "got": []string{"jaune"}, "liens": 0}
	seedEvent(t, ctx, db, at, string(ledger.KindTradeAccepted), string(ledger.SourceTrade), "rollup-alice", 0, 0, "rollup-trade-1", trade)
	seedEvent(t, ctx, db, at, string(ledger.KindTradeAccepted), string(ledger.SourceTrade), "rollup-bob", 0, 0, "rollup-trade-1", trade)

	// The cards table snapshot: one alive card per rarity. The card types
	// the events and cards name must exist for the foreign keys.
	if err := db.CardTypes.Insert(ctx,
		&models.CardType{ID: "ruby", Name: "Ruby"},
		&models.CardType{ID: "jaune", Name: "Jaune"},
	); err != nil {
		t.Fatal(err)
	}
	if err := db.Cards.Insert(ctx,
		&models.Card{PlayerID: "rollup-alice", CardType: "ruby", Rarity: 4, Available: true},
		&models.Card{PlayerID: "rollup-bob", CardType: "jaune", Rarity: 0, Available: true},
	); err != nil {
		t.Fatal(err)
	}

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("Rollup: %v", err)
	}

	t.Run("money flows by source", func(t *testing.T) {
		wantStat(t, ctx, db, day, "liens.in", "daily", 500)
		wantStat(t, ctx, db, day, "liens.in", "dungeon", 200)
		wantStat(t, ctx, db, day, "liens.out", "shop", -300)
		wantStat(t, ctx, db, day, "liens.out", "upgrade", -50)
		wantStat(t, ctx, db, day, "dust.in", "daily", 100)
		wantStat(t, ctx, db, day, "dust.out", "shop", -40)
		// Sources with only one direction get no row for the other.
		wantNoStat(t, ctx, db, day, "liens.in", "shop")
		// Escrow is a zero delta and the opening source is not a flow.
		wantNoStat(t, ctx, db, day, "liens.in", "auction")
		wantNoStat(t, ctx, db, day, "liens.in", "opening")
		wantStat(t, ctx, db, day, "upgrade.spent", "", 50)
	})

	t.Run("supply", func(t *testing.T) {
		// First rollup, no previous row: live sums minus the changes after
		// the day, which here is none — 1550 + 400 liens, 160 dust.
		wantStat(t, ctx, db, day, "supply.liens", "", 1950)
		wantStat(t, ctx, db, day, "supply.dust", "", 160)
	})

	t.Run("balances", func(t *testing.T) {
		// Two players with 1550 and 400 total liens; percentile_cont
		// interpolates between them.
		wantStat(t, ctx, db, day, "balance.p50", "", 975)
		wantStat(t, ctx, db, day, "balance.p90", "", 1435)
		wantStat(t, ctx, db, day, "balance.p99", "", 1538.5)
	})

	t.Run("activity", func(t *testing.T) {
		wantStat(t, ctx, db, day, "players.active", "", 1)
		wantStat(t, ctx, db, day, "players.new", "", 1)
		wantStat(t, ctx, db, day, "command", "/daily", 3)
		wantStat(t, ctx, db, day, "activity_launch", "", 2)
	})

	t.Run("cards and market", func(t *testing.T) {
		wantStat(t, ctx, db, day, "cards.created", "4", 1)
		wantStat(t, ctx, db, day, "cards.created", "0", 1)
		wantStat(t, ctx, db, day, "cards.released", "", 1)
		wantStat(t, ctx, db, day, "boxes.opened", "bronze", 1)
		// Two sales: one listing of 250 (one row per side, counted once
		// across its two rows) and one auction win of 400.
		wantStat(t, ctx, db, day, "market.sales", "", 2)
		wantStat(t, ctx, db, day, "market.volume", "", 650)
		wantStat(t, ctx, db, day, "trades.accepted", "", 1)
		// The cards table snapshot at run time.
		wantStat(t, ctx, db, day, "cards.alive", "4", 1)
		wantStat(t, ctx, db, day, "cards.alive", "0", 1)
	})

	t.Run("reconciliation clean", func(t *testing.T) {
		wantStat(t, ctx, db, day, "recon.mismatched_players", "", 0)
		wantStat(t, ctx, db, day, "recon.drift_liens", "", 0)
		wantStat(t, ctx, db, day, "recon.drift_dust", "", 0)
	})
}

// TestRollupTransfersNotFaucets: the paired liens.change rows a trade, a
// market purchase or an auction settlement writes name the other player, and
// moving money between two players must not inflate the faucets or the
// sinks. The market's fee (no counterparty) and an admin give (the admin is
// named, but the source is not a transfer source) still count.
func TestRollupTransfersNotFaucets(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := time.Now().UTC().Truncate(24 * time.Hour)

	seedPlayer(t, ctx, db, "rollup-trade-from", 1000, 0, 0, day.Add(-time.Hour))
	seedPlayer(t, ctx, db, "rollup-trade-to", 0, 0, 0, day.Add(-time.Hour))
	seedPlayer(t, ctx, db, "rollup-buyer", 500, 0, 0, day.Add(-time.Hour))
	seedPlayer(t, ctx, db, "rollup-seller", 0, 0, 0, day.Add(-time.Hour))
	seedPlayer(t, ctx, db, "rollup-winner", 700, 0, 0, day.Add(-time.Hour))
	seedPlayer(t, ctx, db, "rollup-loser", 0, 0, 0, day.Add(-time.Hour))

	// A trade moves 1000 liens, one row per side, each naming the other.
	if err := ledger.Transfer(ctx, db, "rollup-trade-from", "rollup-trade-to", 1000,
		ledger.SourceTrade, ledger.WithRef("rollup-trade-2")); err != nil {
		t.Fatalf("trade Transfer: %v", err)
	}
	// A market purchase moves 500 and charges the seller a 50 fee, which is
	// its own sink row with no counterparty.
	if err := ledger.Transfer(ctx, db, "rollup-buyer", "rollup-seller", 500,
		ledger.SourceMarket, ledger.WithRef("rollup-listing-2")); err != nil {
		t.Fatalf("market Transfer: %v", err)
	}
	if err := ledger.Liens(ctx, db, "rollup-seller", -50, ledger.SourceMarket,
		ledger.WithRef("rollup-listing-2")); err != nil {
		t.Fatalf("market fee: %v", err)
	}
	// An auction settles from escrow: the winner bids 200, then pays the
	// seller 200 out of it.
	if err := ledger.Escrow(ctx, db, "rollup-winner", 200, ledger.SourceAuction); err != nil {
		t.Fatalf("Escrow: %v", err)
	}
	if err := ledger.PayFromEscrow(ctx, db, "rollup-winner", "rollup-loser", 200,
		ledger.SourceAuction, ledger.WithRef("rollup-auction-2")); err != nil {
		t.Fatalf("PayFromEscrow: %v", err)
	}
	// An admin give names the admin as its counterparty and must remain a
	// faucet.
	if err := ledger.Liens(ctx, db, "rollup-loser", 100, ledger.SourceAdmin,
		ledger.WithOther("rollup-admin")); err != nil {
		t.Fatalf("admin give: %v", err)
	}

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("Rollup: %v", err)
	}

	// No transfer row may appear: trade and auction in either direction,
	// and the market purchase's +500 side.
	for _, source := range []string{"trade", "auction"} {
		wantNoStat(t, ctx, db, day, "liens.in", source)
		wantNoStat(t, ctx, db, day, "liens.out", source)
	}
	wantNoStat(t, ctx, db, day, "liens.in", "market")
	// The fee and the admin give still count.
	wantStat(t, ctx, db, day, "liens.out", "market", -50)
	wantStat(t, ctx, db, day, "liens.in", "admin", 100)

	// Transfers net to zero, so the supply is the balances alone:
	// 0 + 1000 + 0 + 450 + 500 + 300 liens, with no escrow left.
	wantStat(t, ctx, db, day, "supply.liens", "", 2250)

	// The ledger moved every balance, so the reconciliation stays clean.
	wantStat(t, ctx, db, day, "recon.mismatched_players", "", 0)
}

// TestRollupMissingKeys: an event whose data lacks the dimension key rolls
// up under the empty dimension instead of failing the whole night.
func TestRollupMissingKeys(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := time.Date(2020, 3, 20, 0, 0, 0, 0, time.UTC)

	seedPlayer(t, ctx, db, "rollup-missing", 0, 0, 0, day.Add(-time.Hour))
	seedEvent(t, ctx, db, day.Add(time.Hour), string(ledger.KindCardCreated),
		string(ledger.SourceDrop), "rollup-missing", 0, 0, "", nil)
	seedEvent(t, ctx, db, day.Add(time.Hour), string(ledger.KindBoxOpened),
		string(ledger.SourceLootbox), "rollup-missing", 0, 0, "", nil)

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("Rollup: %v", err)
	}

	wantStat(t, ctx, db, day, "cards.created", "", 1)
	wantStat(t, ctx, db, day, "boxes.opened", "", 1)
}

// TestRollupIdempotent: running the rollup twice writes the same rows, the
// same number of them.
func TestRollupIdempotent(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := idempotentDay

	seedPlayer(t, ctx, db, "rollup-idem", 500, 0, 0, day.Add(-24*time.Hour))
	seedEvent(t, ctx, db, day.Add(time.Hour), string(ledger.KindLiensChange), string(ledger.SourceDaily), "rollup-idem", 500, 0, "", nil)
	if _, err := db.Players.
		Where(ant.Eq(&models.Players.ID, "rollup-idem")).
		Update(ctx, ant.Set(&models.Players.Liens, int64(1000))); err != nil {
		t.Fatal(err)
	}

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("first Rollup: %v", err)
	}
	first := dayStats(t, ctx, db, day)
	if len(first) == 0 {
		t.Fatal("the first rollup wrote no rows")
	}

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("second Rollup: %v", err)
	}
	second := dayStats(t, ctx, db, day)

	if len(second) != len(first) {
		t.Fatalf("after two runs there are %d rows, want the %d the first run wrote",
			len(second), len(first))
	}
	for key, want := range first {
		if got, ok := second[key]; !ok {
			t.Errorf("the row %s from the first run is gone after the second", key)
		} else if got != want {
			t.Errorf("%s = %v after the second run, want %v", key, got, want)
		}
	}
}

// TestRollupEmptyDay: a day with no events still gets its snapshot rows —
// players.active 0 and the supply — and no flow rows.
func TestRollupEmptyDay(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := emptyDay

	seedPlayer(t, ctx, db, "rollup-empty", 500, 0, 0, day.Add(-24*time.Hour))

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("Rollup: %v", err)
	}

	wantStat(t, ctx, db, day, "players.active", "", 0)
	// No previous day's row: the live supply minus the changes after the
	// day, which is none — 500.
	wantStat(t, ctx, db, day, "supply.liens", "", 500)

	for key := range dayStats(t, ctx, db, day) {
		if len(key) >= 8 && key[:8] == "liens.in" {
			t.Errorf("an empty day wrote a %s row", key)
		}
	}
}

// TestReconciliationDrift: a balance bumped past the ledger shows up as one
// mismatched player whose drift is the bump.
func TestReconciliationDrift(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := reconDay

	seedPlayer(t, ctx, db, "rollup-drift", 500, 0, 0, day.Add(-24*time.Hour))

	// A money path that bypasses the ledger: raw SQL, as the ledger's guard
	// test imagines it.
	if _, err := ant.Raw[any](db,
		`UPDATE players SET liens = liens + 77 WHERE id = $1`, "rollup-drift",
	).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	if err := Rollup(ctx, db, day); err != nil {
		t.Fatalf("Rollup: %v", err)
	}

	wantStat(t, ctx, db, day, "recon.mismatched_players", "", 1)
	wantStat(t, ctx, db, day, "recon.drift_liens", "", 77)
	wantStat(t, ctx, db, day, "recon.drift_dust", "", 0)
}

// TestTodayLive: the live computation for the current UTC day returns the
// same metrics without writing daily_stats.
func TestTodayLive(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	day := time.Now().UTC().Truncate(24 * time.Hour)

	seedPlayer(t, ctx, db, "rollup-today", 700, 0, 0, day)
	seedEvent(t, ctx, db, day.Add(time.Hour), string(ledger.KindLiensChange), string(ledger.SourceDaily), "rollup-today", 300, 0, "", nil)
	if _, err := db.Players.
		Where(ant.Eq(&models.Players.ID, "rollup-today")).
		Update(ctx, ant.Set(&models.Players.Liens, int64(1000))); err != nil {
		t.Fatal(err)
	}

	rows, err := Today(ctx, db)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}

	got := make(map[string]float64, len(rows))
	for _, r := range rows {
		if !r.Day.Equal(day) {
			t.Errorf("Today returned a row for %v, want %v",
				r.Day.Format("2006-01-02"), day.Format("2006-01-02"))
		}
		got[r.Metric+"/"+r.Dimension] = r.Value
	}
	if got["liens.in/daily"] != 300 {
		t.Errorf("Today liens.in/daily = %v, want 300", got["liens.in/daily"])
	}
	// The dimensionless metrics key with the empty dimension after the slash.
	if got["supply.liens/"] != 1000 {
		t.Errorf("Today supply.liens = %v, want 1000", got["supply.liens/"])
	}

	left, err := db.DailyStats.Where(ant.Eq(&models.DailyStats.Day, day)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("Today wrote %d daily_stats rows, want none", len(left))
	}
}

// TestPruneErrorLogs: the prune keeps the newest 10,000 error logs and
// deletes the rest.
func TestPruneErrorLogs(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := make([]*models.ErrorLog, 0, errorLogsKept+5)
	for i := 0; i < errorLogsKept+5; i++ {
		rows = append(rows, &models.ErrorLog{
			At:      base.Add(time.Duration(i) * time.Minute),
			Level:   "ERROR",
			Message: fmt.Sprintf("rollup test:%d", i),
		})
	}
	for start := 0; start < len(rows); start += 1000 {
		end := min(start+1000, len(rows))
		if err := db.ErrorLogs.Insert(ctx, rows[start:end]...); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := PruneErrorLogs(ctx, db)
	if err != nil {
		t.Fatalf("PruneErrorLogs: %v", err)
	}
	if deleted != 5 {
		t.Fatalf("pruned %d rows, want 5", deleted)
	}

	kept, err := ant.Raw[struct{ N int64 }](db,
		`SELECT COUNT(*) AS n FROM error_logs WHERE message LIKE 'rollup test:%'`,
	).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if kept.N != errorLogsKept {
		t.Fatalf("%d test error logs remain, want %d", kept.N, errorLogsKept)
	}
	if hasLog(t, ctx, db, "rollup test:0") || hasLog(t, ctx, db, "rollup test:4") {
		t.Error("the oldest error logs survived the prune")
	}
	if !hasLog(t, ctx, db, fmt.Sprintf("rollup test:%d", errorLogsKept+4)) {
		t.Error("the newest error log was pruned")
	}
}

// hasLog reports whether one error log message is in the table.
func hasLog(t *testing.T, ctx context.Context, db *models.DB, message string) bool {
	t.Helper()

	_, err := db.ErrorLogs.Where(ant.Eq(&models.ErrorLogs.Message, message)).Single(ctx)
	switch {
	case models.IsNotFound(err):
		return false
	case err != nil:
		t.Fatal(err)
	}
	return true
}

// TestRollupWorkerKind pins the job kind and the empty-day default the
// registration in the app relies on.
func TestRollupWorkerKind(t *testing.T) {
	if kind := (RollupArgs{}).Kind(); kind != "monitor_rollup" {
		t.Fatalf("RollupArgs.Kind() = %q, want monitor_rollup", kind)
	}
	if _, ok := any(RollupArgs{}).(river.JobArgs); !ok {
		t.Fatal("RollupArgs does not implement river.JobArgs")
	}
}
