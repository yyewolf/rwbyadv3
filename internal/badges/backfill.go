package badges

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// backfillBatch is how many players one page of the backfill checks, so the
// players table never loads at once.
const backfillBatch = 500

// BackfillArgs awards the collection badges players completed before
// badges existed. It runs once at startup: every card-gaining path already
// checks collections since, so the backfill only catches the sets that were
// complete before the badge system deployed.
type BackfillArgs struct{}

func (BackfillArgs) Kind() string { return "badges_backfill" }

// BackfillWorker answers BackfillArgs. It holds only the database: the
// check needs no Discord client, and badges cannot depend on the deps
// package.
type BackfillWorker struct {
	river.WorkerDefaults[BackfillArgs]
	DB *models.DB
}

func (w *BackfillWorker) Work(ctx context.Context, _ *river.Job[BackfillArgs]) error {
	awarded, err := Backfill(ctx, w.DB, cards.Cards, time.Now())
	if awarded > 0 {
		slog.Info("badges backfill awarded badges", "count", awarded)
	}

	return err
}

// Backfill awards every collection badge each player already completed,
// paging through the players by id. It returns how many badges were newly
// awarded. A player's check never fails the backfill: Collect rolls it
// back and logs, leaving the badge for the next ownership change.
func Backfill(ctx context.Context, db *models.DB, cs map[string]*cards.Card, now time.Time) (int, error) {
	awarded := 0

	last := ""
	for {
		q := db.Players.OrderBy(&models.Players.ID).Limit(backfillBatch)
		if last != "" {
			q = q.Where(ant.Gt(&models.Players.ID, last))
		}

		players, err := q.All(ctx)
		if err != nil {
			return awarded, err
		}
		if len(players) == 0 {
			break
		}

		for _, p := range players {
			// The opening source: these badges are part of the state
			// players carried before the ledger did.
			awarded += len(Collect(ctx, db, ledger.SourceOpening, p.ID, cs, now))
		}

		if len(players) < backfillBatch {
			break
		}
		last = players[len(players)-1].ID
	}

	return awarded, nil
}
