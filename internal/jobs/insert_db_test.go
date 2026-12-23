package jobs

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type strangerArgs struct{}

func (strangerArgs) Kind() string { return "no_worker_here" }

// TestInsertWithoutWorker queues a job this process has no worker for, as the
// web module does when the bot runs elsewhere.
func TestInsertWithoutWorker(t *testing.T) {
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
	client, _, err := New(pool)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := client.InsertTx(ctx, tx, strangerArgs{}, nil); err != nil {
		t.Errorf("insert without a worker: %v", err)
	}
}
