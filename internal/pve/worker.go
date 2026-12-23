package pve

import (
	"context"
	"uuid"

	"github.com/riverqueue/river"
)

// TurnTimeoutArgs applies a missed turn deadline, unique per fight and turn.
type TurnTimeoutArgs struct {
	FightID uuid.UUID `json:"fight_id"`
	Turn    int       `json:"turn"`
}

func (TurnTimeoutArgs) Kind() string { return "pve_turn_timeout" }

type turnTimeoutWorker struct {
	river.WorkerDefaults[TurnTimeoutArgs]
	e *Engine
}

func (w *turnTimeoutWorker) Work(ctx context.Context, job *river.Job[TurnTimeoutArgs]) error {
	return w.e.TurnTimeout(ctx, job.Args.FightID, job.Args.Turn)
}

// RegisterWorkers adds the PvE workers to the job client. Call once, before
// the client starts.
func RegisterWorkers(e *Engine) {
	river.AddWorker(e.deps.Workers, &turnTimeoutWorker{e: e})
}
