// Package jobs sets up River, the Postgres-backed job queue that runs
// delayed, retried and periodic work.
package jobs

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	sloglogrus "github.com/samber/slog-logrus/v2"
	"github.com/sirupsen/logrus"
)

type Client = river.Client[pgx.Tx]

// New creates a River client with an empty worker bundle. Workers and
// periodic jobs are added before Start, as the commands register.
func New(pool *pgxpool.Pool) (*Client, *river.Workers, error) {
	workers := river.NewWorkers()

	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger: slog.New(sloglogrus.Option{Level: slog.LevelWarn, Logger: logrus.StandardLogger()}.NewLogrusHandler()),
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 20},
		},
		Workers: workers,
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
