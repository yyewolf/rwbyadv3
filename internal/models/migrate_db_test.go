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

// TestEVHundredthsMigration needs the database at exactly migration 00024 —
// the last one with integer EV — for the same reason as above. It inserts a
// card at EV 3 and an open session at start 2 / unbanked 1, applies the
// remaining migrations, and expects centi-EV: the card at 300 and the
// session at 200/100.
func TestEVHundredthsMigration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("migration_ev_%d", time.Now().UnixNano())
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

	// The database as it was before centi-EV: integer EV.
	if _, err := provider.UpTo(ctx, 24); err != nil {
		t.Fatalf("migrating to 00024: %v", err)
	}

	playerID := "migration-ev-test"
	if _, err := db.ExecContext(ctx, `INSERT INTO players
		(id, created_at, updated_at, username, liens, liens_in_auction, gold_stars, level, experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots)
		VALUES ($1, now(), now(), 'migration-ev', 0, 0, 0, 1, 0, 30, 1, 0)`,
		playerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO card_types (id, name, s_categories) VALUES ('ruby', 'Ruby Rose', 'team rwby;huntress')`); err != nil {
		t.Fatal(err)
	}
	cardID := "00000000-0000-0000-0000-0000000000e5"
	if _, err := db.ExecContext(ctx,
		`INSERT INTO cards (id, created_at, updated_at, player_id, card_type, position, available, level, experience_points, experience_points_threshold, rarity, buffs, individual_value, metadata, owned_at, effort_value)
		VALUES ($1, now(), now(), $2, 'ruby', 0, true, 1, 0, 30, 0, 0, 71.23, '{}', now(), 3)`,
		cardID, playerID); err != nil {
		t.Fatal(err)
	}
	sessionID := "00000000-0000-0000-0000-0000000000e6"
	if _, err := db.ExecContext(ctx,
		`INSERT INTO card_upgrade_sessions (id, created_at, updated_at, player_id, card_id, start_ev, unbanked, pushes, fee, status, expires_at)
		VALUES ($1, now(), now(), $2, $3, 2, 1, 0, 5000, 'open', now() + interval '10 minutes')`,
		sessionID, playerID, cardID); err != nil {
		t.Fatal(err)
	}

	// The centi migration scales every stored EV by 100.
	if _, err := provider.UpTo(ctx, 25); err != nil {
		t.Fatalf("migrating to 00025: %v", err)
	}

	var gotCardEV int64
	if err := db.QueryRowContext(ctx,
		`SELECT effort_value FROM cards WHERE id = $1`, cardID,
	).Scan(&gotCardEV); err != nil {
		t.Fatal(err)
	}
	if gotCardEV != 300 {
		t.Errorf("a card at EV 3 became %d, want 300", gotCardEV)
	}

	var gotStart, gotUnbanked int64
	if err := db.QueryRowContext(ctx,
		`SELECT start_ev, unbanked FROM card_upgrade_sessions WHERE id = $1`, sessionID,
	).Scan(&gotStart, &gotUnbanked); err != nil {
		t.Fatal(err)
	}
	if gotStart != 200 || gotUnbanked != 100 {
		t.Errorf("a session at 2/1 became %d/%d, want 200/100", gotStart, gotUnbanked)
	}
}

// TestRenameGoldStarsKeepsBalances needs the database at exactly migration
// 00026 — the last one with the gold_stars column. It inserts a player at
// gold_stars = 7, applies the remaining migrations, and expects the renamed
// dust column to hold the same 7, with no gold_stars column left behind.
func TestRenameGoldStarsKeepsBalances(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("migration_dust_%d", time.Now().UnixNano())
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

	// The database as it was before the rename: gold stars.
	if _, err := provider.UpTo(ctx, 26); err != nil {
		t.Fatalf("migrating to 00026: %v", err)
	}

	playerID := "migration-dust-test"
	if _, err := db.ExecContext(ctx, `INSERT INTO players
		(id, created_at, updated_at, username, liens, liens_in_auction, gold_stars, level, experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots)
		VALUES ($1, now(), now(), 'migration-dust', 0, 0, 7, 1, 0, 30, 1, 0)`,
		playerID); err != nil {
		t.Fatal(err)
	}

	// The rename keeps every balance.
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating to head: %v", err)
	}

	var gotDust int64
	if err := db.QueryRowContext(ctx,
		`SELECT dust FROM players WHERE id = $1`, playerID,
	).Scan(&gotDust); err != nil {
		t.Fatal(err)
	}
	if gotDust != 7 {
		t.Errorf("a player at 7 gold stars kept %d Dust, want 7", gotDust)
	}

	var goldColumns int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.columns
		 WHERE table_name = 'players' AND column_name = 'gold_stars'`,
	).Scan(&goldColumns); err != nil {
		t.Fatal(err)
	}
	if goldColumns != 0 {
		t.Error("the players table still has a gold_stars column")
	}
}

// TestDungeonFloorVersionMigration needs the database at exactly migration
// 00027 — the last one without floor_version. It inserts an active run,
// applies the remaining migrations, and expects the run to keep floor
// version 1: a run from before the mine pass rebuilds the floor it started
// on, never a versioned one.
func TestDungeonFloorVersionMigration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	scratch := fmt.Sprintf("migration_floorversion_%d", time.Now().UnixNano())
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

	// The database as it was before the floor version column.
	if _, err := provider.UpTo(ctx, 27); err != nil {
		t.Fatalf("migrating to 00027: %v", err)
	}

	playerID := "migration-floorversion"
	if _, err := db.ExecContext(ctx, `INSERT INTO players
		(id, created_at, updated_at, username, liens, liens_in_auction, dust, level, experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots)
		VALUES ($1, now(), now(), 'migration-floorversion', 0, 0, 0, 1, 0, 30, 1, 0)`,
		playerID); err != nil {
		t.Fatal(err)
	}
	runID := "00000000-0000-0000-0000-0000000000e7"
	if _, err := db.ExecContext(ctx, `INSERT INTO dungeons
		(id, created_at, updated_at, player_id, seed, status, guild_id, channel_id, card_id, room, hp, cleared, opened, taken, last_seen_at)
		VALUES ($1, now(), now(), $2, 42, 'active', 'g', 'c', '00000000-0000-0000-0000-0000000000e8', 0, 100, '[]', '[]', '[]', now())`,
		runID, playerID); err != nil {
		t.Fatal(err)
	}

	// The new column fills existing runs with version 1, whatever the code
	// generates for new ones.
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating to head: %v", err)
	}

	var gotFloorVersion int64
	if err := db.QueryRowContext(ctx,
		`SELECT floor_version FROM dungeons WHERE id = $1`, runID,
	).Scan(&gotFloorVersion); err != nil {
		t.Fatal(err)
	}
	if gotFloorVersion != 1 {
		t.Errorf("an existing run got floor_version %d, want 1", gotFloorVersion)
	}
}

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
