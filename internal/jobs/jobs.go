// Package jobs sets up River, the Postgres-backed job queue that runs
// delayed, retried and periodic work.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

type Client = river.Client[pgx.Tx]

// New creates a River client with an empty worker bundle. Workers and
// periodic jobs are added before Start, as the commands register.
func New(pool *pgxpool.Pool) (*Client, *river.Workers, error) {
	workers := river.NewWorkers()

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger: slog.Default(),
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 20},
		},
		Workers: workers,
		// Only the bot module registers workers, but the web and game
		// modules queue jobs for it, from processes of their own when the
		// modules are split: an insert must not need the worker here.
		SkipUnknownJobCheck: true,
	})
	if err != nil {
		return nil, nil, err
	}

	return client, workers, nil
}

// Migrate creates or upgrades River's own tables.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}

	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)

	return err
}

// Unique makes an insert a no-op while a job with the same kind and
// arguments is still pending, scheduled, running or completed.
func Unique() *river.InsertOpts {
	return &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// UniqueAt is Unique for a job that runs at a set time.
func UniqueAt(at time.Time) *river.InsertOpts {
	opts := Unique()
	opts.ScheduledAt = at
	return opts
}
