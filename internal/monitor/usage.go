// Package monitor fills the monitoring tables game code must not block on:
// usage counts and active days are aggregated in memory and flushed in
// batches, and warn/error log records are queued by an slog handler and
// written asynchronously. Nothing here can fail or slow a player's action,
// and the error writer never logs through the handler that queues its
// failures.
package monitor

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// flushInterval is how often Run writes the pending state out.
const flushInterval = 30 * time.Second

// flushTimeout bounds one flush's database work, so a slow database never
// holds the flusher longer than the next flush is due.
const flushTimeout = 10 * time.Second

// usageKey is one pending count: a kind (command or activity_launch) and a
// name, on one UTC day.
type usageKey struct {
	day  time.Time
	kind string
	name string
}

// Usage aggregates command counts and active days in memory and writes them
// to usage_counts and player_days in batches. Every method is safe to call
// on a nil Usage, which keeps the wiring optional where the process has no
// monitoring to do.
type Usage struct {
	db *models.DB

	mu sync.Mutex

	// pending counts one (day, kind, name) since the last flush.
	pending map[usageKey]int64

	// seen holds the players already marked today, so one player costs one
	// player_days write per day per process.
	seen map[string]struct{}

	// pendingSeen holds the player day rows waiting for the next flush.
	pendingSeen []models.PlayerDay

	// day is the UTC day the pending state belongs to.
	day time.Time

	// done closes when Run returns, so shutdown can wait for the final
	// flush.
	done chan struct{}
}

// NewUsage builds a usage counter over db; db may be nil, which makes Flush
// a no-op.
func NewUsage(db *models.DB) *Usage {
	return &Usage{
		db:      db,
		pending: make(map[usageKey]int64),
		seen:    make(map[string]struct{}),
		done:    make(chan struct{}),
	}
}

// Wait blocks until Run has returned and its final flush is over.
func (u *Usage) Wait() { <-u.done }

// Count adds one use of kind name today. kind is "command" (the full
// interaction path) or "activity_launch".
func (u *Usage) Count(kind, name string) {
	if u == nil {
		return
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	u.pending[usageKey{day: u.todayLocked(), kind: kind, name: name}]++
}

// Seen marks playerID active today, once per day per process: the database
// de-duplicates too, but the in-memory set keeps it to one write per player
// per day.
func (u *Usage) Seen(playerID string) {
	if u == nil {
		return
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	day := u.todayLocked()
	if _, ok := u.seen[playerID]; ok {
		return
	}
	u.seen[playerID] = struct{}{}
	u.pendingSeen = append(u.pendingSeen, models.PlayerDay{Day: day, PlayerID: playerID})
}

// todayLocked returns today at midnight UTC, rolling the per-day state when
// the day changed. The caller holds the lock.
func (u *Usage) todayLocked() time.Time {
	day := time.Now().UTC().Truncate(24 * time.Hour)
	if !day.Equal(u.day) {
		u.day = day
		u.seen = make(map[string]struct{})
	}
	return day
}

// Pending returns a copy of the counts waiting for the next flush, keyed
// "kind name". Tests use it to check aggregation without a database.
func (u *Usage) Pending() map[string]int64 {
	if u == nil {
		return nil
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	out := make(map[string]int64, len(u.pending))
	for k, n := range u.pending {
		out[k.kind+" "+k.name] = n
	}
	return out
}

// Flush writes the pending counts and player days to the database and
// empties the in-memory state, ready for the next batch. Counts upsert as
// count = usage_counts.count + EXCLUDED.count; player days insert with ON
// CONFLICT DO NOTHING.
//
// A failed flush keeps everything it did not write, for the next one: the
// seen set stays as it is, so the player days come back exactly once.
func (u *Usage) Flush(ctx context.Context) error {
	if u == nil || u.db == nil {
		return nil
	}

	u.mu.Lock()
	pending := u.pending
	u.pending = make(map[usageKey]int64, len(pending))
	pendingSeen := u.pendingSeen
	u.pendingSeen = nil
	u.mu.Unlock()

	if len(pending) == 0 && len(pendingSeen) == 0 {
		return nil
	}

	// The insert stops at the first failure: what is written is done, and
	// the rest goes back below.
	written := make(map[usageKey]bool, len(pending))
	var err error
	for key, n := range pending {
		// The inserted value n is EXCLUDED.count, so the upsert adds this
		// batch to whatever the day already had.
		if _, err = u.db.UsageCounts.Upsert(ctx, &models.UsageCount{
			Day:   key.day,
			Kind:  key.kind,
			Name:  key.name,
			Count: n,
		}, ant.OnConflict(&models.UsageCounts.Day).
			And(ant.F(&models.UsageCounts.Kind)).
			And(ant.F(&models.UsageCounts.Name)).
			Set(ant.Inc(&models.UsageCounts.Count, n))); err != nil {
			break
		}
		written[key] = true
	}

	if err == nil && len(pendingSeen) > 0 {
		rows := make([]*models.PlayerDay, len(pendingSeen))
		for i := range pendingSeen {
			rows[i] = &pendingSeen[i]
		}
		_, err = u.db.PlayerDays.InsertMany(ctx, rows,
			ant.WithConflict(ant.OnConflict(&models.PlayerDays.Day).
				And(ant.F(&models.PlayerDays.PlayerID)).DoNothing()))
	}

	if err != nil {
		u.mu.Lock()
		for key, n := range pending {
			if !written[key] {
				u.pending[key] += n
			}
		}
		u.pendingSeen = append(u.pendingSeen, pendingSeen...)
		u.mu.Unlock()
		return err
	}

	return nil
}

// Run flushes every 30 seconds until ctx ends, then flushes what is left
// with a context of its own. The app starts it once and cancels the
// context on shutdown.
func (u *Usage) Run(ctx context.Context) {
	if u == nil {
		return
	}
	defer close(u.done)

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), flushTimeout)
			defer cancel()
			if err := u.Flush(final); err != nil {
				slog.Error("monitor: the final usage flush failed", "err", err)
			}
			return
		case <-ticker.C:
			fctx, cancel := context.WithTimeout(ctx, flushTimeout)
			if err := u.Flush(fctx); err != nil {
				slog.Error("monitor: the usage flush failed", "err", err)
			}
			cancel()
		}
	}
}
