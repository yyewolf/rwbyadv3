package upgrade

import (
	"context"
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
func (e *Engine) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &autoBankWorker{e: e})
}
