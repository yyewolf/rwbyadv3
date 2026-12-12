package models

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant/dialect/postgres"
	antmigrate "github.com/skudra-go/ant/migrate"
)

// TestMigrationsUpToDate fails when a model changed with no migration:
// run go run ./cmd/migrate diff <name> from the repository root.
func TestMigrationsUpToDate(t *testing.T) {
	err := antmigrate.Run[DB](t.Context(), postgres.Dialect, []string{"check"}, MigrateConfig("."))
	if err != nil {
		t.Fatal(err)
	}
}

// TestSchemaMatchesModels applies the goose migrations to an empty database
// and checks that the result is exactly what the models expect.
// It needs a disposable database: TEST_DATABASE_URL=postgres://...
func TestSchemaMatchesModels(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	err = antmigrate.Run[DB](ctx, postgres.Dialect, []string{"drift", "--dsn", dsn}, MigrateConfig("."))
	if err != nil {
		t.Fatalf("the migrations and the models disagree: %v", err)
	}
}
