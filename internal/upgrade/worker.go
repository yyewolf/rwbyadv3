package upgrade

import (
	"context"
	"time"
	"uuid"

	"github.com/riverqueue/river"
)

// AutoBankArgs banks a session that sat idle past its deadline, unique per
// session and push count: every hit re-arms the deadline with a fresh push
// count, so a pending job always names one attempt of that session.
type AutoBankArgs struct {
	SessionID uuid.UUID `json:"session_id"`
	Pushes    int       `json:"pushes"`
}

func (AutoBankArgs) Kind() string { return "upgrade_auto_bank" }

// insertOpts carries the insert options the scheduling helper shares: a
// scheduled time and uniqueness by args.
func insertOpts(at time.Time) *river.InsertOpts {
	return &river.InsertOpts{
		ScheduledAt: at,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

type autoBankWorker struct {
	river.WorkerDefaults[AutoBankArgs]
	e *Engine
}

func (w *autoBankWorker) Work(ctx context.Context, job *river.Job[AutoBankArgs]) error {
	retryIn, err := w.e.Expire(ctx, job.Args.SessionID, job.Args.Pushes)
	if err != nil {
		return err
	}
	if retryIn > 0 {
		return river.JobSnooze(retryIn)
	}
	return nil
}

// RegisterWorkers adds the auto-bank worker to the job client. Call once,
// before the client starts.
func RegisterWorkers(e *Engine) {
	river.AddWorker(e.deps.Workers, &autoBankWorker{e: e})
}
