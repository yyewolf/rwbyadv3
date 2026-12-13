package arenas

import (
	"context"
	"log/slog"

	"uuid"

	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// ArenaDeadlineArgs ends an arena whose deadline has passed, unique per
// arena, so a restart never doubles it.
type ArenaDeadlineArgs struct {
	ArenaID uuid.UUID `json:"arena_id"`
}

func (ArenaDeadlineArgs) Kind() string { return "arena_deadline" }

type deadlineWorker struct {
	river.WorkerDefaults[ArenaDeadlineArgs]
	d *deps.Deps
}

func (w *deadlineWorker) Work(ctx context.Context, job *river.Job[ArenaDeadlineArgs]) error {
	return Deadline(ctx, w.d, job.Args.ArenaID)
}

// registerWorkers adds the arena workers to the job client. Call once,
// before the client starts.
func registerWorkers(d *deps.Deps) {
	river.AddWorker(d.Workers, &deadlineWorker{d: d})
}

// Deadline ends an arena that ran out of time: the arena is lost, its open
// fights finish as timeouts, and nobody gets loot. An arena that already
// ended is left alone.
func Deadline(ctx context.Context, d *deps.Deps, arenaID uuid.UUID) error {
	var lost *models.Arena
	err := d.DB.Tx(ctx, func(tx *models.DB) error {
		a, err := tx.Arenas.
			Where(ant.Eq(&models.Arenas.ID, arenaID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}
		if a.Status != models.ArenaActive {
			return nil
		}

		a.Status = models.ArenaLost
		if _, err := tx.Arenas.UpdateMany(ctx, []*models.Arena{a},
			ant.F(&models.Arenas.Status),
		); err != nil {
			return err
		}

		if e := pve.Current(); e != nil {
			if _, err := e.EndForArena(ctx, tx, arenaID, models.PveResultTimeout); err != nil {
				return err
			}
		}

		lost = a
		return nil
	})
	if err != nil {
		return err
	}

	if lost != nil {
		if err := EditMessage(ctx, d, lost); err != nil {
			slog.Error("could not update the arena message", "err", err, "arena_id", arenaID)
		}
	}
	return nil
}
