package monitor

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// AltsArgs scores the giver → receiver pairs of the last 30 days into
// pair_flags. The nightly schedule (registered in internal/app) runs it just
// after the rollup, so the ledger day it reads is already closed.
type AltsArgs struct{}

// Kind is the River job kind.
func (AltsArgs) Kind() string { return "monitor_alts" }

// AltsWorker replaces pair_flags with the nightly alt-farming score. The
// database comes from deps at registration.
type AltsWorker struct {
	river.WorkerDefaults[AltsArgs]
	DB *models.DB
}

// Work computes the score over the 30 days before now.
func (w *AltsWorker) Work(ctx context.Context, _ *river.Job[AltsArgs]) error {
	return ComputeAlts(ctx, w.DB, time.Now())
}
