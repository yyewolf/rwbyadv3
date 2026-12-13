package dungeons

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// AbandonIdleAfter is how long an active run may go without a heartbeat —
// a socket connect or a save — before the abandon job ends it. The spec's
// "still active at the next limit reset" is covered: a run idle that long is
// idle well over 30 minutes.
const AbandonIdleAfter = 30 * time.Minute

// AbandonArgs ends the idle active runs as knockouts. A periodic job inserts it
// every 10 minutes, so a run the player walked away from is finished within
// 40 minutes and they may enter again.
type AbandonArgs struct{}

func (AbandonArgs) Kind() string { return "dungeon_abandon" }

// AbandonWorker answers AbandonArgs.
type AbandonWorker struct {
	river.WorkerDefaults[AbandonArgs]
	Deps *deps.Deps
}

func (w *AbandonWorker) Work(ctx context.Context, _ *river.Job[AbandonArgs]) error {
	ended, err := AbandonIdle(ctx, w.Deps.DB)
	for _, run := range ended {
		slog.Info("abandoned an idle dungeon run", "run_id", run.ID, "player_id", run.PlayerID)
		// The channel hears about it like about any other finished run.
		if w.Deps.Jobs == nil {
			continue
		}
		if _, jerr := w.Deps.Jobs.Insert(ctx, DungeonResultArgs{RunID: run.ID}, nil); jerr != nil {
			slog.Error("could not queue an abandoned run's result", "err", jerr, "run_id", run.ID)
		}
	}
	return err
}

// AbandonIdle finishes every active run whose LastSeenAt is older than
// AbandonIdleAfter as a knockout: the same payout as a lost fight, half of
// each taken kind rounded down. Each run is re-read and re-checked under its
// row lock, so a player who came back while the job was listing keeps their
// run. It returns the runs it ended.
func AbandonIdle(ctx context.Context, db *models.DB) ([]*models.Dungeon, error) {
	cutoff := time.Now().Add(-AbandonIdleAfter)

	idle, err := db.Dungeons.
		Where(
			ant.Eq(&models.Dungeons.Status, models.DungeonActive),
			ant.Lt(&models.Dungeons.LastSeenAt, cutoff),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}

	var ended []*models.Dungeon
	for _, run := range idle {
		var finished bool
		err := db.Tx(ctx, func(tx *models.DB) error {
			row, err := tx.Dungeons.
				Where(ant.Eq(&models.Dungeons.ID, run.ID)).
				ForUpdate().
				Single(ctx)
			if err != nil {
				return err
			}
			if row.Status != models.DungeonActive || row.LastSeenAt.After(cutoff) {
				// The run ended or the player came back meanwhile: leave it.
				return nil
			}
			if _, err := finishActiveTx(ctx, tx, row, false); err != nil {
				return err
			}
			finished = true
			return nil
		})
		if err != nil {
			return ended, err
		}
		if finished {
			ended = append(ended, run)
		}
	}

	return ended, nil
}
