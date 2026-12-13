package dungeons

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// DungeonResultArgs announces a finished run in the channel it was launched
// from. It is queued by the hub's FinishRun once the payout went through,
// so the bot module — not the game module's websocket loop — owns the
// Discord traffic.
type DungeonResultArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

func (DungeonResultArgs) Kind() string { return "dungeon_result" }

type resultWorker struct {
	river.WorkerDefaults[DungeonResultArgs]
	d *deps.Deps
}

// RegisterWorkers adds the dungeon result worker to the job client. Call
// once at startup, before the client starts.
func RegisterWorkers(d *deps.Deps) {
	river.AddWorker(d.Workers, &resultWorker{d: d})
}

func (w *resultWorker) Work(ctx context.Context, job *river.Job[DungeonResultArgs]) error {
	// A game module without a bot has nobody to post to.
	if w.d.Client == nil {
		return nil
	}

	run, err := w.d.DB.Dungeons.Find(ctx, job.Args.RunID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil // the row is history: nothing to announce
		}
		return err
	}
	if run.ChannelID == "" {
		return nil
	}

	player, err := w.d.DB.Players.Where(ant.Eq(&models.Players.ID, run.PlayerID)).Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}

	action := "was knocked out"
	if run.Status == models.DungeonWon {
		action = "beat the boss"
	}
	reward := Payout(run.Taken.V, run.Status == models.DungeonWon)

	ch, err := snowflake.Parse(run.ChannelID)
	if err != nil {
		return fmt.Errorf("dungeons: bad run channel %q: %w", run.ChannelID, err)
	}
	msg := fmt.Sprintf("**%s** cleared %d rooms and %s: %d Liens, %s.",
		player.Username, len(run.Cleared.V), action, reward.Liens, boxList(reward.Boxes))
	if _, err := w.d.Client.Rest.CreateMessage(ch, discord.NewMessageCreate().WithContent(msg)); err != nil {
		slog.Error("could not post the dungeon result", "err", err, "run_id", run.ID)
	}
	return nil
}

// boxList renders a payout's boxes as a line: "1 classic box, 2 classic
// grimm boxes", or "no boxes" when there are none.
func boxList(boxes map[models.LootBoxType]int) string {
	parts := make([]string, 0, len(boxes))
	for _, kind := range []models.LootBoxType{models.LootBoxClassic, models.LootBoxClassicGrimm, models.LootBoxRare} {
		n := boxes[kind]
		if n <= 0 {
			continue
		}
		label := strings.ReplaceAll(string(kind), "_", " ")
		plural := "es"
		if n == 1 {
			plural = ""
		}
		parts = append(parts, fmt.Sprintf("%d %s box%s", n, label, plural))
	}
	if len(parts) == 0 {
		return "no boxes"
	}
	return strings.Join(parts, ", ")
}
