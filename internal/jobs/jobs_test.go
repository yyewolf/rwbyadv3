package jobs

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type pingArgs struct {
	N int `json:"n"`
}

func (pingArgs) Kind() string { return "test_ping" }

type pingWorker struct {
	river.WorkerDefaults[pingArgs]
	got chan int
}

func (w *pingWorker) Work(_ context.Context, job *river.Job[pingArgs]) error {
	w.got <- job.Args.N
	return nil
}

// TestQueue needs a disposable Postgres: TEST_DATABASE_URL=postgres://...
func TestQueue(t *testing.T) {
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

	client, workers, err := New(pool)
	if err != nil {
		t.Fatal(err)
	}

	// Registered after New, as the commands do
	w := &pingWorker{got: make(chan int, 2)}
	river.AddWorker(workers, w)

	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(context.Background())

	opts := Unique()
	opts.ScheduledAt = time.Now().Add(time.Second)

	// Uniqueness covers completed jobs too, so each run needs its own args.
	n := int(time.Now().UnixNano() % 1_000_000_000)

	first, err := client.Insert(ctx, pingArgs{N: n}, opts)
	if err != nil {
		t.Fatal(err)
	}

	second, err := client.Insert(ctx, pingArgs{N: n}, opts)
	if err != nil {
		t.Fatal(err)
	}

	if !second.UniqueSkippedAsDuplicate || second.Job.ID != first.Job.ID {
		t.Fatalf("second insert should be skipped as a duplicate, got job %d", second.Job.ID)
	}

	select {
	case got := <-w.got:
		if got != n {
			t.Fatalf("got %d, want %d", got, n)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("job was not worked")
	}
}
