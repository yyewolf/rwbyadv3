package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// impersonal are the tables that hold nothing about a person.
var impersonal = []string{
	"arenas", "card_releases", "card_types", "comeback_guilds", "daily_stats", "goose_db_version", "guild_settings", "hunts", "usage_counts",
	"river_client", "river_client_queue", "river_leader", "river_migration", "river_notification", "river_queue",
}

// testPool opens a scratch database of its own: these tests put a row in
// every table, which would get in the way of the packages that count rows in
// the shared one.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	scratch := fmt.Sprintf("privacy_test_%d", rand.Int64())
	admin := func(ctx context.Context, sql string) error {
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close(ctx) }()
		_, err = conn.Exec(ctx, sql)
		return err
	}
	if err := admin(t.Context(), "CREATE DATABASE "+scratch); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin(context.Background(), "DROP DATABASE IF EXISTS "+scratch+" WITH (FORCE)"); err != nil {
			t.Logf("could not drop %s: %v", scratch, err)
		}
	})

	u.Path = "/" + scratch
	pool, err := pgxpool.New(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// newID is a Discord id no other test uses.
func newID() string { return fmt.Sprintf("99%016d", rand.Int64N(1e16)) }

func column[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) []T {
	t.Helper()
	rows, err := pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[T])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// seed inserts one row into table, filling every column that has to have a
// value from its type, so a new column does not break the test.
func seed(t *testing.T, pool *pgxpool.Pool, table string, set map[string]any) {
	t.Helper()
	var names, values []string
	var args []any
	for name, v := range set {
		args = append(args, v)
		names = append(names, name)
		values = append(values, fmt.Sprintf("$%d", len(args)))
	}
	for _, c := range column[string](t, pool, `SELECT column_name || ' ' || udt_name FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = $1 AND is_nullable = 'NO' AND is_identity = 'NO' AND column_default IS NULL`, table) {
		name, kind, _ := strings.Cut(c, " ")
		if _, ok := set[name]; ok {
			continue
		}
		value := map[string]string{
			"text": "'x'", "int8": "1", "int4": "1", "float8": "0", "bool": "false", "uuid": "gen_random_uuid()",
			"timestamptz": "now()", "date": "current_date", "jsonb": "'{}'",
		}[kind]
		if value == "" {
			t.Fatalf("%s.%s: no test value for a %s", table, name, kind)
		}
		names = append(names, name)
		values = append(values, value)
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(names, ", "), strings.Join(values, ", "))
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", table, err)
	}
}

// seedPerson gives a new player rows in every table, dealing with other.
func seedPerson(t *testing.T, pool *pgxpool.Pool) (id, other string) {
	t.Helper()
	id, other = newID(), newID()
	cardType := "privacy-test-" + id[2:]
	seed(t, pool, "card_types", map[string]any{"id": cardType})
	seed(t, pool, "players", map[string]any{"id": id})
	seed(t, pool, "players", map[string]any{"id": other})
	card := column[string](t, pool, "SELECT gen_random_uuid()::text")[0]
	seed(t, pool, "cards", map[string]any{"id": card, "player_id": id, "card_type": cardType})

	seed(t, pool, "listings", map[string]any{"player_id": id, "card_id": card})
	seed(t, pool, "trades", map[string]any{"initiator_id": other, "receiver_id": id, "status": "pending"})
	seed(t, pool, "duels", map[string]any{"challenger_id": id, "opponent_id": other, "winner_id": other, "status": "finished"})
	seed(t, pool, "pair_flags", map[string]any{"giver_id": id, "receiver_id": other})
	seed(t, pool, "github_stars", map[string]any{"player_id": id, "id": rand.Int64()})
	seed(t, pool, "cookies", map[string]any{"player_id": id, "id": "secret-" + id[2:]})
	seed(t, pool, "auth_states", map[string]any{"player_id": id})
	seed(t, pool, "hunt_votes", map[string]any{"player_id": id})
	seed(t, pool, "activity_launches", map[string]any{"player_id": id, "instance_id": card})
	seed(t, pool, "player_card_favorites", map[string]any{"player_id": id, "card_id": card})
	seed(t, pool, "expeditions", map[string]any{"player_id": id, "card_id": card, "status": "active"})
	seed(t, pool, "veterans", map[string]any{"discord_id": id})
	seed(t, pool, "error_logs", map[string]any{"attrs": map[string]any{"user_id": id}})
	seed(t, pool, "river_job", map[string]any{"kind": "privacy_test", "args": map[string]any{"player_id": id}})
	for _, table := range []string{"player_limits", "player_settings", "dailies"} {
		seed(t, pool, table, map[string]any{"player_id": id, "id": rand.Int64()})
	}
	for _, table := range []string{"pve_fights", "card_upgrade_sessions", "loot_boxes", "player_badges", "player_days"} {
		seed(t, pool, table, map[string]any{"player_id": id})
	}
	seed(t, pool, "dungeons", map[string]any{"player_id": id, "status": "won"})
	seed(t, pool, "events", map[string]any{"player_id": id, "other_player_id": other, "liens_delta": -70})
	seed(t, pool, "events", map[string]any{
		"player_id": other, "other_player_id": id, "liens_delta": 70,
		"data": map[string]any{"from": id, "type": "ruby"},
	})
	return id, other
}

// TestEveryTableIsAccountedFor makes a new table choose: it holds personal
// data and joins stores, or it does not and joins impersonal.
func TestEveryTableIsAccountedFor(t *testing.T) {
	pool := testPool(t)
	known := slices.Clone(impersonal)
	for _, s := range stores {
		known = append(known, s.table)
	}
	for _, table := range column[string](t, pool, "SELECT tablename::text FROM pg_tables WHERE schemaname = 'public'") {
		if !slices.Contains(known, table) {
			t.Errorf("table %s: add it to stores if it holds anything about a player, or to impersonal", table)
		}
	}
}

func TestEraseLeavesNothing(t *testing.T) {
	pool := testPool(t)
	id, other := seedPerson(t, pool)

	dry, err := Erase(t.Context(), pool, id, false)
	if err != nil {
		t.Fatal(err)
	}
	if n := column[int64](t, pool, "SELECT count(*) FROM players WHERE id = $1", id)[0]; n != 1 {
		t.Fatal("the dry run deleted the player")
	}

	done, err := Erase(t.Context(), pool, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dry, done) {
		t.Errorf("the dry run said %v, the real one did %v", dry, done)
	}
	for _, s := range stores {
		if s.table == "auctions" || s.table == "auction_bids" {
			continue // these refuse the deletion, see TestEraseWaits
		}
		if !slices.ContainsFunc(done, func(c Count) bool { return c.Table == s.table }) {
			t.Errorf("nothing was deleted from %s", s.table)
		}
	}

	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		left, err := sweep(t.Context(), tx, id)
		if len(left) > 0 {
			t.Errorf("still named in %v", left)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// The other player keeps their account and their money's history.
	kept := column[string](t, pool, `SELECT liens_delta || ' ' || (other_player_id IS NULL) || ' ' || data::text
FROM events WHERE player_id = $1`, other)
	if len(kept) != 1 || kept[0] != `70 true {"type": "ruby"}` {
		t.Errorf("the other player's history is %v", kept)
	}
	if n := column[int64](t, pool, "SELECT count(*) FROM players WHERE id = $1", other)[0]; n != 1 {
		t.Error("the other player is gone")
	}

	again, err := Erase(t.Context(), pool, id, true)
	if err != nil || len(again) != 0 {
		t.Errorf("a second run deleted %v, %v", again, err)
	}
}

// TestEraseWaits: a bid holds the bidder's liens for the seller, so neither
// side can go while the auction runs.
func TestEraseWaits(t *testing.T) {
	pool := testPool(t)
	id, other := seedPerson(t, pool)
	card := column[string](t, pool, "SELECT id::text FROM cards WHERE player_id = $1", id)[0]
	auction := column[string](t, pool, "SELECT gen_random_uuid()::text")[0]
	seed(t, pool, "auctions", map[string]any{"id": auction, "player_id": id, "card_id": card})
	seed(t, pool, "auction_bids", map[string]any{"auction_id": auction, "player_id": other})

	for _, person := range []string{id, other} {
		var busy ErrBusy
		if _, err := Erase(t.Context(), pool, person, true); !errors.As(err, &busy) {
			t.Errorf("erasing one side of an open auction answered %v", err)
		}
	}
	if n := column[int64](t, pool, "SELECT count(*) FROM events WHERE player_id = $1", id)[0]; n != 1 {
		t.Error("a refused deletion deleted something")
	}
}

func TestExport(t *testing.T) {
	pool := testPool(t)
	id, other := seedPerson(t, pool)

	raw, err := Export(t.Context(), pool, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), other) {
		t.Error("the copy names another player")
	}
	if strings.Contains(string(raw), "secret-") {
		t.Error("the copy holds a session cookie")
	}

	var out struct {
		Data map[string][]map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for _, s := range stores {
		if s.internal || s.table == "auctions" || s.table == "auction_bids" {
			continue
		}
		if len(out.Data[s.table]) == 0 {
			t.Errorf("the copy leaves out %s", s.table)
		}
	}
}

func TestBadID(t *testing.T) {
	for _, id := range []string{"", "1", "%", "<@254833691438743552>"} {
		if _, err := Erase(t.Context(), nil, id, true); !errors.Is(err, ErrBadID) {
			t.Errorf("Erase(%q) = %v", id, err)
		}
		if _, err := Export(t.Context(), nil, id, time.Now()); !errors.Is(err, ErrBadID) {
			t.Errorf("Export(%q) = %v", id, err)
		}
	}
}
