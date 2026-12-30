package models

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// TestStarRewardMigration runs 00032 over star rows as 00031 left them:
// empty account ids become NULL, and of the players that verified with one
// GitHub account only the first keeps it, so the unique constraint holds.
func TestStarRewardMigration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("migration_stars_%d", time.Now().UnixNano())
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
	u.Path = "/" + scratch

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

	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationsFS())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 31); err != nil {
		t.Fatalf("migrating to 00031: %v", err)
	}

	// Four players: one never verified, two verified with account 7 (the
	// first wins), one with account 9.
	rows := []struct {
		player, account string
		starred         bool
	}{
		{"stars-none", "", false},
		{"stars-first", "7", true},
		{"stars-second", "7", true},
		{"stars-other", "9", true},
	}
	for _, r := range rows {
		insertBarePlayer(t, ctx, db, r.player)
		if _, err := db.ExecContext(ctx, `INSERT INTO github_stars
			(created_at, updated_at, player_id, github_user_id, has_starred)
			VALUES (now(), now(), $1, $2, $3)`, r.player, r.account, r.starred); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating to head: %v", err)
	}

	want := map[string]struct {
		account sql.NullString
		starred bool
	}{
		"stars-none":   {sql.NullString{}, false},
		"stars-first":  {sql.NullString{String: "7", Valid: true}, true},
		"stars-second": {sql.NullString{}, false},
		"stars-other":  {sql.NullString{String: "9", Valid: true}, true},
	}
	for player, w := range want {
		var account sql.NullString
		var starred bool
		var rewarded sql.NullTime
		if err := db.QueryRowContext(ctx,
			`SELECT github_user_id, has_starred, rewarded_at FROM github_stars WHERE player_id = $1`, player,
		).Scan(&account, &starred, &rewarded); err != nil {
			t.Fatal(err)
		}
		if account != w.account || starred != w.starred || rewarded.Valid {
			t.Errorf("%s: account %v, starred %v, rewarded %v; want %v, %v, unrewarded", player, account, starred, rewarded.Valid, w.account, w.starred)
		}
	}
}

// insertBarePlayer inserts a player filling every required column with a
// zero of its type, so the test does not pin the players schema.
func insertBarePlayer(t *testing.T, ctx context.Context, db *sql.DB, id string) {
	t.Helper()

	cols, err := db.QueryContext(ctx, `SELECT column_name, data_type FROM information_schema.columns
		WHERE table_name = 'players' AND is_nullable = 'NO' AND column_default IS NULL AND column_name <> 'id'`)
	if err != nil {
		t.Fatal(err)
	}
	defer cols.Close()

	names, values := []string{"id"}, []string{"$1"}
	for cols.Next() {
		var name, typ string
		if err := cols.Scan(&name, &typ); err != nil {
			t.Fatal(err)
		}
		zero := "0"
		switch {
		case strings.Contains(typ, "char"), typ == "text":
			zero = "''"
		case typ == "boolean":
			zero = "false"
		case strings.HasPrefix(typ, "timestamp"):
			zero = "now()"
		case typ == "jsonb", typ == "json":
			zero = "'{}'"
		}
		names = append(names, `"`+name+`"`)
		values = append(values, zero)
	}
	if err := cols.Err(); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(ctx, "INSERT INTO players ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(values, ", ")+")", id); err != nil {
		t.Fatal(err)
	}
}
