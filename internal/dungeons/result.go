package dungeons

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// DungeonResultArgs announces a finished run: in the server's announcement
// channel when it set one, else in the channel the run was launched from.
// It is queued by the hub's FinishRun once the payout went through, so the
// bot module — not the game module's websocket loop — owns the Discord
// traffic.
type DungeonResultArgs struct {
	RunID uuid.UUID `json:"run_id"`
}

func (DungeonResultArgs) Kind() string { return "dungeon_result" }

// Deps is what the dungeon workers read: the runs, players and guild
// settings from the database, the job client a finished run's result is
// queued on, and Discord to post the result announcement. Discord may be
// nil (tests): the announcements are skipped, like on a game module without
// a bot.
type Deps struct {
	DB      *models.DB
	Jobs    *jobs.Client
	Discord Sender
}

// Sender is the slice of rest.Rest the result announcement needs.
type Sender interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

type resultWorker struct {
	river.WorkerDefaults[DungeonResultArgs]
	d Deps
}

// RegisterWorkers adds the dungeon result worker to the job client. Call
// once at startup, before the client starts.
func RegisterWorkers(workers *river.Workers, d Deps) {
	river.AddWorker(workers, &resultWorker{d: d})
}

func (w *resultWorker) Work(ctx context.Context, job *river.Job[DungeonResultArgs]) error {
	// A game module without a bot has nobody to post to.
	if w.d.Discord == nil {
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

	ch, err := destination(ctx, w.d.DB, run)
	if err != nil {
		return fmt.Errorf("dungeons: bad channel for a result: %w", err)
	}
	msg := resultLine(player.Username, len(run.Cleared.V), action, reward, takenDust(run.Taken.V))
	if _, err := w.d.Discord.CreateMessage(ch, discord.NewMessageCreate().WithContent(msg)); err != nil {
		slog.Error("could not post the dungeon result", "err", err, "run_id", run.ID)
	}
	return nil
}

// destination is the channel a finished run is announced in: the server's
// announcement channel when the run has a guild and set one, else where the
// run was launched. A settings lookup that fails keeps the launch channel —
// a finished run must still be heard somewhere.
func destination(ctx context.Context, db *models.DB, run *models.Dungeon) (snowflake.ID, error) {
	where := run.ChannelID
	if run.GuildID != "" {
		if setting, err := db.GuildSettingFor(ctx, run.GuildID); err != nil {
			slog.Error("could not load the guild settings for a dungeon result", "err", err, "guild_id", run.GuildID)
		} else {
			where = channelFor(setting, run.ChannelID)
		}
	}
	return snowflake.Parse(where)
}

// channelFor is where a server hears of a finished run: its announcement
// channel when it set one, else where the run was launched. The same rule
// the box drops follow.
func channelFor(s *models.GuildSetting, launchChannelID string) string {
	if s.NotificationChannelID != nil && *s.NotificationChannelID != "" {
		return *s.NotificationChannelID
	}
	return launchChannelID
}

// resultLine renders a finished run's announcement: who cleared how many
// rooms and how it ended, what the payout paid, and the Dust crystal's
// fate — paid on a win, lost with the run.
func resultLine(username string, rooms int, action string, reward Reward, dustTaken int) string {
	var dust string
	if reward.Won && reward.Dust > 0 {
		dust = fmt.Sprintf(", %d ✨ Dust", reward.Dust)
	} else if !reward.Won && dustTaken > 0 {
		dust = "; the Dust crystal was lost"
	}
	return fmt.Sprintf("**%s** cleared %d rooms and %s: %d Liens, %s%s.",
		username, rooms, action, reward.Liens, boxList(reward.Boxes), dust)
}

// takenDust totals the Dust crystals a run took, however it ended.
func takenDust(taken []models.DungeonPickup) int {
	dust := 0
	for _, p := range taken {
		if p.Kind == pickupKindDust {
			dust += p.Amount
		}
	}
	return dust
}

// boxList renders a payout's boxes as a line: "1 classic box, 2 rare
// boxes", or "no boxes" when there are none.
func boxList(boxes map[models.LootBoxType]int) string {
	parts := make([]string, 0, len(boxes))
	for _, kind := range []models.LootBoxType{models.LootBoxClassic, models.LootBoxRare} {
		n := boxes[kind]
		if n <= 0 {
			continue
		}
		label := string(kind)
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
