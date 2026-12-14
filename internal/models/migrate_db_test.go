package models

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// TestMigrationRemapsBoxes needs the database at exactly migration 00016 —
// the last one that still knows the six v2 box types — but TEST_DATABASE_URL
// is shared and other tests in this package migrate it all the way. The test
// therefore creates its own scratch database on the same server, applies the
// migrations up to 00016 there, inserts loot boxes typed classic_grimm,
// rare_grimm and limited, then applies 00017 and expects the tiers to fold
// onto classic, rare and special with a limited box's card kept.
func TestMigrationRemapsBoxes(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("migration_remaps_%d", time.Now().UnixNano())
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

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationsFS())
	if err != nil {
		t.Fatal(err)
	}

	// The database as it was before the tiers: six box types.
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatalf("migrating to 00016: %v", err)
	}

	playerID := "migration-boxes-test"
	if _, err := db.ExecContext(ctx, `INSERT INTO players
		(id, created_at, updated_at, username, liens, liens_in_auction, gold_stars, level, experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots)
		VALUES ($1, now(), now(), 'migration-test', 0, 0, 0, 1, 0, 30, 1, 0)`,
		playerID); err != nil {
		t.Fatal(err)
	}

	card := "ruby"
	rows := []struct {
		id         string
		oldType    string
		wantType   string
		cardTypeID *string
	}{
		{"00000000-0000-0000-0000-000000000001", "classic_grimm", "classic", nil},
		{"00000000-0000-0000-0000-000000000002", "rare_grimm", "rare", nil},
		{"00000000-0000-0000-0000-000000000003", "limited", "special", &card},
	}
	for _, r := range rows {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO loot_boxes (id, created_at, updated_at, player_id, type, card_type_id) VALUES ($1, now(), now(), $2, $3, $4)`,
			r.id, playerID, r.oldType, r.cardTypeID,
		); err != nil {
			t.Fatalf("inserting a %s box: %v", r.oldType, err)
		}
	}

	// The tiers migration folds the old names away.
	if _, err := provider.UpTo(ctx, 17); err != nil {
		t.Fatalf("migrating to 00017: %v", err)
	}

	for _, r := range rows {
		var gotType string
		var gotCard *string
		if err := db.QueryRowContext(ctx,
			`SELECT type, card_type_id FROM loot_boxes WHERE id = $1`, r.id,
		).Scan(&gotType, &gotCard); err != nil {
			t.Fatal(err)
		}
		if gotType != r.wantType {
			t.Errorf("a %s box became %q, want %q", r.oldType, gotType, r.wantType)
		}
		if (gotCard == nil) != (r.cardTypeID == nil) ||
			(gotCard != nil && *gotCard != *r.cardTypeID) {
			t.Errorf("a %s box's card_type_id = %v, want %v", r.oldType, gotCard, r.cardTypeID)
		}
	}
}
