package models

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// migrationProvider builds a goose provider over the embedded migrations, as
// Migrate does, so a test can stop at an older schema version. A test
// database of its own never contends, so it takes no advisory lock.
func migrationProvider(db *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectPostgres, db, migrationsFS())
}

// jsonFloat reads a number out of a jsonb column: ant decodes numbers in a
// map[string]any as json.Number, so an interface holds text until converted.
func jsonFloat(t *testing.T, v any) float64 {
	t.Helper()

	number, ok := v.(json.Number)
	if !ok {
		t.Fatalf("got %T(%v) from jsonb, want a JSON number", v, v)
	}

	out, err := number.Float64()
	if err != nil {
		t.Fatalf("%v is not a number: %v", number, err)
	}

	return out
}

// TestMonitoringTablesRoundTrip runs against TEST_DATABASE_URL: the
// monitoring tables keep what an event, a usage count, a player day, an
// error log, a daily stat and a pair flag put in them.
func TestMonitoringTablesRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run last to first: the rows are deleted before the pool closes.
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := ant.Wrap[DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	playerID := "monitoring-roundtrip-test"
	if err := db.Players.Insert(ctx, NewPlayer(playerID, "monitoring-roundtrip-test")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&Events.PlayerID, playerID)).Delete(ctx)
		_, _ = db.UsageCounts.Where(ant.Eq(&UsageCounts.Kind, "test")).Delete(ctx)
		_, _ = db.PlayerDays.Where(ant.Eq(&PlayerDays.PlayerID, playerID)).Delete(ctx)
		_, _ = db.ErrorLogs.Where(ant.Eq(&ErrorLogs.Message, "test: monitoring round trip")).Delete(ctx)
		_, _ = db.DailyStats.Where(ant.Eq(&DailyStats.Metric, "test.metric")).Delete(ctx)
		_, _ = db.PairFlags.Where(ant.Eq(&PairFlags.GiverID, playerID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&Players.ID, playerID)).Delete(ctx)
	})

	day := time.Now().UTC().Truncate(24 * time.Hour)

	other := "monitoring-counterparty-test"
	card := uuid.New()
	ref := "monitoring-ref-test"
	event := &Event{
		At:            time.Now().Truncate(time.Microsecond),
		Kind:          "test.kind",
		Source:        "test",
		PlayerID:      playerID,
		OtherPlayerID: &other,
		CardID:        &card,
		LiensDelta:    150,
		DustDelta:     2,
		RefID:         &ref,
		Data:          map[string]any{"price": 250, "note": "round trip"},
	}
	if err := db.Events.Insert(ctx, event); err != nil {
		t.Fatal(err)
	}
	gotEvent, err := db.Events.Find(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotEvent.Kind != "test.kind" || gotEvent.Source != "test" || gotEvent.PlayerID != playerID {
		t.Errorf("event = kind %q, source %q, player %q; want test.kind, test, %s",
			gotEvent.Kind, gotEvent.Source, gotEvent.PlayerID, playerID)
	}
	if gotEvent.OtherPlayerID == nil || *gotEvent.OtherPlayerID != other {
		t.Errorf("event.OtherPlayerID = %v, want %s", gotEvent.OtherPlayerID, other)
	}
	if gotEvent.CardID == nil || *gotEvent.CardID != card {
		t.Errorf("event.CardID = %v, want %s", gotEvent.CardID, card)
	}
	if gotEvent.RefID == nil || *gotEvent.RefID != ref {
		t.Errorf("event.RefID = %v, want %s", gotEvent.RefID, ref)
	}
	if gotEvent.LiensDelta != 150 || gotEvent.DustDelta != 2 {
		t.Errorf("event deltas = liens %+d, dust %+d; want liens +150, dust +2", gotEvent.LiensDelta, gotEvent.DustDelta)
	}
	if !gotEvent.At.Equal(event.At) {
		t.Errorf("event.At = %v, want %v", gotEvent.At, event.At)
	}
	if gotEvent.Data["note"] != "round trip" {
		t.Errorf("event.Data[note] = %v, want round trip", gotEvent.Data["note"])
	}
	if price := jsonFloat(t, gotEvent.Data["price"]); price != float64(250) {
		t.Errorf("event.Data[price] = %v, want 250", gotEvent.Data["price"])
	}

	count := &UsageCount{Day: day, Kind: "test", Name: "monitoring-roundtrip-test", Count: 7}
	if err := db.UsageCounts.Insert(ctx, count); err != nil {
		t.Fatal(err)
	}
	gotCount, err := db.UsageCounts.FindKey(ctx, day, "test", "monitoring-roundtrip-test")
	if err != nil {
		t.Fatal(err)
	}
	if !gotCount.Day.Equal(day) || gotCount.Kind != "test" || gotCount.Name != "monitoring-roundtrip-test" || gotCount.Count != 7 {
		t.Errorf("usage count = %v %s %s %d; want %v test monitoring-roundtrip-test 7",
			gotCount.Day, gotCount.Kind, gotCount.Name, gotCount.Count, day)
	}

	playerDay := &PlayerDay{Day: day, PlayerID: playerID}
	if err := db.PlayerDays.Insert(ctx, playerDay); err != nil {
		t.Fatal(err)
	}
	gotDay, err := db.PlayerDays.FindKey(ctx, day, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if !gotDay.Day.Equal(day) || gotDay.PlayerID != playerID {
		t.Errorf("player day = %v %s; want %v %s", gotDay.Day, gotDay.PlayerID, day, playerID)
	}

	log := &ErrorLog{
		At:      time.Now().Truncate(time.Microsecond),
		Level:   "warn",
		Message: "test: monitoring round trip",
		Attrs:   map[string]any{"player": playerID, "attempt": 2},
	}
	if err := db.ErrorLogs.Insert(ctx, log); err != nil {
		t.Fatal(err)
	}
	gotLog, err := db.ErrorLogs.Find(ctx, log.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotLog.Level != "warn" || gotLog.Message != "test: monitoring round trip" {
		t.Errorf("error log = level %q, message %q; want warn, test: monitoring round trip",
			gotLog.Level, gotLog.Message)
	}
	if !gotLog.At.Equal(log.At) {
		t.Errorf("error log At = %v, want %v", gotLog.At, log.At)
	}
	if gotLog.Attrs["player"] != playerID || len(gotLog.Attrs) != 2 {
		t.Errorf("error log attrs = %v, want player %s and one more", gotLog.Attrs, playerID)
	}

	// A stat with no dimension keeps "" as its dimension.
	stat := &DailyStat{Day: day, Metric: "test.metric", Dimension: "", Value: 12.5}
	if err := db.DailyStats.Insert(ctx, stat); err != nil {
		t.Fatal(err)
	}
	gotStat, err := db.DailyStats.FindKey(ctx, day, "test.metric", "")
	if err != nil {
		t.Fatal(err)
	}
	if !gotStat.Day.Equal(day) || gotStat.Metric != "test.metric" || gotStat.Dimension != "" || gotStat.Value != 12.5 {
		t.Errorf("daily stat = %v %s %q %v; want %v test.metric \"\" 12.5",
			gotStat.Day, gotStat.Metric, gotStat.Dimension, gotStat.Value, day)
	}

	flag := &PairFlag{
		GiverID:         playerID,
		ReceiverID:      "monitoring-receiver-test",
		Score:           0.75,
		GivenValue:      900,
		ReceivedValue:   100,
		OneWay:          0.5,
		IncomeShare:     0.25,
		GiverAgeDays:    42,
		GiverLevel:      7,
		GiverDaysActive: 3,
		ComputedAt:      time.Now().Truncate(time.Microsecond),
	}
	if err := db.PairFlags.Insert(ctx, flag); err != nil {
		t.Fatal(err)
	}
	gotFlag, err := db.PairFlags.FindKey(ctx, playerID, "monitoring-receiver-test")
	if err != nil {
		t.Fatal(err)
	}
	if gotFlag.Score != 0.75 {
		t.Errorf("pair flag score = %v, want 0.75", gotFlag.Score)
	}
	if gotFlag.GivenValue != 900 || gotFlag.ReceivedValue != 100 {
		t.Errorf("pair flag value = given %d, received %d; want 900 and 100", gotFlag.GivenValue, gotFlag.ReceivedValue)
	}
	if gotFlag.OneWay != 0.5 || gotFlag.IncomeShare != 0.25 {
		t.Errorf("pair flag ratios = one-way %v, income share %v; want 0.5 and 0.25", gotFlag.OneWay, gotFlag.IncomeShare)
	}
	if gotFlag.GiverAgeDays != 42 || gotFlag.GiverLevel != 7 || gotFlag.GiverDaysActive != 3 {
		t.Errorf("pair flag giver = %d days old, level %d, %d days active; want 42, 7 and 3",
			gotFlag.GiverAgeDays, gotFlag.GiverLevel, gotFlag.GiverDaysActive)
	}
	if !gotFlag.ComputedAt.Equal(flag.ComputedAt) {
		t.Errorf("pair flag ComputedAt = %v, want %v", gotFlag.ComputedAt, flag.ComputedAt)
	}
}

// TestOpeningBalances runs on its own scratch database: it keeps the player
// at migration 00024, before the events table exists, and 00025 then gives
// every existing player one opening event per non-zero balance, so from day
// one SUM(deltas) == balance.
func TestOpeningBalances(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("opening_balances_%d", time.Now().UnixNano())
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
	t.Cleanup(pool.Close)

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	provider, err := migrationProvider(db)
	if err != nil {
		t.Fatal(err)
	}

	// The database as it was before the monitoring tables.
	if _, err := provider.UpTo(ctx, 24); err != nil {
		t.Fatalf("migrating to 00024: %v", err)
	}

	game, err := ant.Wrap[DB](postgres.Dialect, db, ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	// A raw insert naming gold_stars: at 00024 the balance column still has
	// its old name, and the current models would write dust.
	player := NewPlayer("opening-balance-test", "opening-balance-test")
	if _, err := db.ExecContext(ctx, `INSERT INTO players
		(id, created_at, updated_at, username, liens, liens_in_auction, gold_stars, level, experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots)
		VALUES ($1, now(), now(), $2, 1200, 300, 4, 1, 0, 30, 1, 0)`,
		player.ID, player.Username); err != nil {
		t.Fatal(err)
	}

	// The monitoring migration records the balance the player already had.
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("applying 00025: %v", err)
	}

	events, err := game.Events.Where(ant.Eq(&Events.PlayerID, player.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var liens, dust []*Event
	for _, e := range events {
		switch e.Kind {
		case "liens.opening":
			liens = append(liens, e)
		case "dust.opening":
			dust = append(dust, e)
		}
	}

	if len(events) != 2 || len(liens) != 1 || len(dust) != 1 {
		t.Fatalf("got %d events for the player (%d liens.opening, %d dust.opening), want exactly one of each",
			len(events), len(liens), len(dust))
	}

	if liens[0].Source != "opening" || liens[0].LiensDelta != 1500 || liens[0].DustDelta != 0 {
		t.Errorf("liens.opening: source %q, liens %+d, dust %+d; want source opening, liens +1500, dust 0",
			liens[0].Source, liens[0].LiensDelta, liens[0].DustDelta)
	}
	if dust[0].Source != "opening" || dust[0].LiensDelta != 0 || dust[0].DustDelta != 4 {
		t.Errorf("dust.opening: source %q, liens %+d, dust %+d; want source opening, liens 0, dust +4",
			dust[0].Source, dust[0].LiensDelta, dust[0].DustDelta)
	}
}
