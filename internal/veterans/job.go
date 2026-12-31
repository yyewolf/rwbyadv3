package veterans

import (
	"context"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// JobArgs claims the welcome-back pack of every unclaimed veteran who
// already has a v3 player — people who started v3 before the import — and
// purges the expired unclaimed rows. The periodic job runs it every 15
// minutes, starting on boot.
type JobArgs struct{}

func (JobArgs) Kind() string { return "veterans" }

// Deps is what the veterans job reads: the veterans and players from the
// database, the job client the welcome DM queues on, and the embed color
// from the config.
type Deps struct {
	DB     *models.DB
	Jobs   *jobs.Client
	Config *env.Config
}

// JobWorker answers JobArgs.
type JobWorker struct {
	river.WorkerDefaults[JobArgs]
	Deps Deps
}

func (w *JobWorker) Work(ctx context.Context, _ *river.Job[JobArgs]) error {
	counts, err := RunJob(ctx, w.Deps, cards.Cards, time.Now())
	if counts != (JobCounts{}) {
		slog.Info("veterans job run",
			"claimed", counts.Claimed,
			"purged", counts.Purged,
			"waiting", counts.Waiting,
			"failed", counts.Failed,
		)
	}

	return err
}

// JobCounts is what one run of the job reports for logging.
type JobCounts struct {
	// Claimed is how many packs were granted, each with its DM queued.
	Claimed int

	// Purged is how many expired unclaimed rows were deleted.
	Purged int

	// Waiting is how many rows stayed because their Discord id has no v3
	// player yet: /begin claims them, or a later run of this job once
	// they have one.
	Waiting int

	// Failed is how many claims errored; each is logged, and the row
	// stays unclaimed so the next run retries it.
	Failed int
}

// RunJob claims every unclaimed, unexpired veterans row whose Discord id
// has a v3 player — each claim in its own transaction, like /begin, so the
// row lock keeps both from granting twice — then deletes the unclaimed rows
// older than ClaimWindow. A single claim's error is logged and its row left
// for the next run; only listing the rows or the purge fails the job.
func RunJob(ctx context.Context, d Deps, cs map[string]*cards.Card, now time.Time) (JobCounts, error) {
	var counts JobCounts
	db := d.DB

	rows, err := db.Veterans.
		Where(
			ant.IsNull(&models.Veterans.ClaimedAt),
			ant.Gte(&models.Veterans.ImportedAt, now.Add(-ClaimWindow)),
		).
		All(ctx)
	if err != nil {
		return counts, err
	}

	// Only ids with a player can claim: the badge's foreign key refuses
	// the rest, and /begin claims those instead.
	players := make(map[string]*models.Player, len(rows))
	if len(rows) > 0 {
		ids := make([]string, len(rows))
		for i, row := range rows {
			ids[i] = row.DiscordID
		}
		found, err := db.Players.Where(ant.In(&models.Players.ID, ids...)).All(ctx)
		if err != nil {
			return counts, err
		}
		for _, p := range found {
			players[p.ID] = p
		}
	}

	for _, row := range rows {
		player, ok := players[row.DiscordID]
		if !ok {
			counts.Waiting++
			continue
		}

		claimed, err := claimOne(ctx, db, row.DiscordID, cs, now)
		if err != nil {
			counts.Failed++
			slog.Error("could not claim a veteran pack", "err", err)
			continue
		}
		if claimed == nil {
			// /begin claimed it while the job listed the rows, or the
			// import crossed the window edge: nothing to grant.
			continue
		}

		counts.Claimed++
		Welcome(d, player, claimed)
	}

	purged, err := db.Veterans.
		Where(
			ant.IsNull(&models.Veterans.ClaimedAt),
			ant.Lt(&models.Veterans.ImportedAt, now.Add(-ClaimWindow)),
		).
		Delete(ctx)
	if err != nil {
		return counts, err
	}
	counts.Purged = int(purged)

	return counts, nil
}

// claimOne runs one Claim in its own transaction: /begin and this job race
// on the same row, the row lock decides, and the loser sees the claim stamp.
func claimOne(ctx context.Context, db *models.DB, discordID string, cs map[string]*cards.Card, now time.Time) (*Claimed, error) {
	var claimed *Claimed
	err := db.Tx(ctx, func(tx *models.DB) error {
		var err error
		claimed, err = Claim(ctx, tx, discordID, cs, now)
		return err
	})

	return claimed, err
}

// Welcome queues the DM of a pack granted outside /begin: the same welcome
// text the /begin reply adds. If the player closed their DMs the send job is
// cancelled — the badge and the boxes are already theirs, for /profile and
// /open to show.
func Welcome(d Deps, player *models.Player, claimed *Claimed) {
	notifications.DispatchDm(d.Jobs, player, notifications.DmCategoryDaily,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Welcome back :").
					WithColor(d.Config.App.BotColor).
					WithDescription(WelcomeBack(claimed)),
			),
	)
}
