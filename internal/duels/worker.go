package duels

import (
	"context"
	"uuid"

	"github.com/riverqueue/river"
)

// ExpireArgs marks a still-pending challenge expired, 5 minutes after the
// challenge.
type ExpireArgs struct {
	DuelID uuid.UUID `json:"duel_id"`
}

func (ExpireArgs) Kind() string { return "duel_expire" }

// TurnTimeoutArgs applies a missed turn deadline, unique per duel and turn.
type TurnTimeoutArgs struct {
	DuelID uuid.UUID `json:"duel_id"`
	Turn   int       `json:"turn"`
}

func (TurnTimeoutArgs) Kind() string { return "duel_turn_timeout" }

type expireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	e *Engine
}

func (w *expireWorker) Work(ctx context.Context, job *river.Job[ExpireArgs]) error {
	return w.e.ExpirePending(ctx, job.Args.DuelID)
}

type turnTimeoutWorker struct {
	river.WorkerDefaults[TurnTimeoutArgs]
	e *Engine
}

func (w *turnTimeoutWorker) Work(ctx context.Context, job *river.Job[TurnTimeoutArgs]) error {
	return w.e.TurnTimeout(ctx, job.Args.DuelID, job.Args.Turn)
}

// RegisterWorkers adds the duel workers to the job client. Call once, before
// the client starts.
func (e *Engine) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &expireWorker{e: e})
	river.AddWorker(workers, &turnTimeoutWorker{e: e})
}
