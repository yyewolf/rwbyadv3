package monitor

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the pgx database/sql driver
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// recordingHandler keeps every record it is given, so tests can assert what
// reached the inner handler.
type recordingHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	h.records = append(h.records, r)
	h.mu.Unlock()
	return nil
}

func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingHandler) WithGroup(string) slog.Handler      { return h }

func (h *recordingHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.records)
}

// TestErrorHandlerNeverBlocks: with no writer started, logging 5,000 errors
// returns promptly and the inner handler still got every record, the full
// queue dropped.
func TestErrorHandlerNeverBlocks(t *testing.T) {
	inner := &recordingHandler{}
	h := NewErrorHandler(inner)
	logger := slog.New(h)

	start := time.Now()
	for i := 0; i < 5000; i++ {
		logger.Error("boom", slog.Int("i", i))
	}
	elapsed := time.Since(start)
	if elapsed >= time.Second {
		t.Fatalf("5,000 errors took %v with no writer running, want under 1s", elapsed)
	}
	if got := inner.count(); got != 5000 {
		t.Fatalf("inner got %d records, want 5000", got)
	}
	if len(h.queue) != errorQueueSize {
		t.Fatalf("queue holds %d records, want it full at %d (the rest dropped)", len(h.queue), errorQueueSize)
	}
}

// TestErrorHandlerNoRecursion: the writer's insert fails against a database
// that never connects, and — as in production, where models.Open gets
// slog.Default() — that database logs its failed statement through the
// wrapping handler itself. The failure is logged through inner only, so the
// queue stays empty and the loop ends.
func TestErrorHandlerNoRecursion(t *testing.T) {
	inner := &recordingHandler{}
	h := NewErrorHandler(inner)

	sqlDB, err := sql.Open("pgx", "postgres://monitor:monitor@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := ant.Wrap[models.DB](postgres.Dialect, sqlDB, ant.WithLogger(slog.New(h)))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.Start(ctx, db)

	logger := slog.New(h)
	logger.Error("the only record I queued")

	// Three records on inner once the failure is over: the queued one,
	// ant's failed-statement log, and the writer's own failure log.
	deadline := time.Now().Add(5 * time.Second)
	for inner.count() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("the writer never logged its failure; inner holds %d records", inner.count())
		}
		time.Sleep(5 * time.Millisecond)
	}

	time.Sleep(100 * time.Millisecond)

	if n := inner.count(); n != 3 {
		t.Fatalf("inner holds %d records, want exactly 3 (the record, ant's failed-statement log, the writer's failure log); a recursion would keep growing", n)
	}
	if n := len(h.queue); n != 0 {
		t.Fatalf("the queue holds %d records after the writer failed, want 0 (no recursion)", n)
	}

	// Wait returns once the writer has drained and returned.
	cancel()
	waited := make(chan struct{})
	go func() {
		h.Wait()
		close(waited)
	}()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after the writer's context was canceled")
	}
}

// TestErrorHandlerLevels: info records are not queued; warn and error
// records queue with the handler's pre-attrs and the record's attrs
// flattened into one map.
func TestErrorHandlerLevels(t *testing.T) {
	inner := &recordingHandler{}
	h := NewErrorHandler(inner)
	logger := slog.New(h).With(slog.String("scope", "levels"))

	logger.Info("fine")
	if len(h.queue) != 0 {
		t.Fatalf("an info record was queued (queue holds %d)", len(h.queue))
	}

	logger.Warn("careful", slog.Int("n", 2))
	logger.Error("bad")
	if len(h.queue) != 2 {
		t.Fatalf("queue holds %d records, want the warn and the error", len(h.queue))
	}

	rec := <-h.queue
	if rec.level != "WARN" || rec.message != "careful" {
		t.Fatalf("first record = %s %q, want WARN \"careful\"", rec.level, rec.message)
	}
	if rec.attrs["scope"] != "levels" || rec.attrs["n"] != int64(2) {
		t.Fatalf("record attrs = %v, want scope and n flattened into one map", rec.attrs)
	}

	rec = <-h.queue
	if rec.level != "ERROR" || rec.message != "bad" {
		t.Fatalf("second record = %s %q, want ERROR \"bad\"", rec.level, rec.message)
	}
	if rec.at.IsZero() {
		t.Error("queued record has no time")
	}
}
