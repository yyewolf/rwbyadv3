package notifications

import (
	"context"
	"errors"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// DM categories, so players can turn each of them off in /settings.
const (
	DmCategoryLevelUp     = "level_up"
	DmCategoryCardLevelUp = "card_level_up"
	DmCategoryMarket      = "market"
	DmCategoryTrades      = "trades"
	DmCategoryDungeons    = "dungeons"
	DmCategoryDaily       = "daily"
	DmCategoryMissions    = "missions"
	// Hunts has no setting: a hunt sends one DM per goal at most.
	DmCategoryHunts = "hunts"
	// Gifts has no setting: an admin chose to write to this player.
	DmCategoryGifts = "gifts"
)

// SendDmArgs sends a direct message to a player. Components travel apart
// from the message because they only decode through UnmarshalComponent.
// Category routes the DM through the player's notification settings.
type SendDmArgs struct {
	PlayerID   string                       `json:"player_id"`
	Category   string                       `json:"category,omitempty"`
	Message    discord.MessageCreate        `json:"message"`
	Components []discord.UnmarshalComponent `json:"components,omitempty"`
}

func (SendDmArgs) Kind() string { return "send_dm" }

func UnmarshalComponents(components []discord.UnmarshalComponent) []discord.LayoutComponent {
	containerComponents := make([]discord.LayoutComponent, len(components))
	for i := range components {
		containerComponents[i] = components[i].Component.(discord.LayoutComponent)
	}
	return containerComponents
}

func MarshalComponents(components []discord.LayoutComponent) []discord.UnmarshalComponent {
	unmarshalComponents := make([]discord.UnmarshalComponent, len(components))
	for i := range components {
		unmarshalComponents[i] = discord.UnmarshalComponent{
			Component: components[i],
		}
	}
	return unmarshalComponents
}

// DispatchDm queues a DM to the player on the job client.
func DispatchDm(queue *jobs.Client, p *models.Player, category string, m discord.MessageCreate, components ...discord.UnmarshalComponent) {
	dispatchDm(context.Background(), queue, p.ID, category, m, components...)
}

func dispatchDm(ctx context.Context, queue *jobs.Client, playerID string, category string, m discord.MessageCreate, components ...discord.UnmarshalComponent) {
	_, err := queue.Insert(ctx, SendDmArgs{
		PlayerID:   playerID,
		Category:   category,
		Message:    m,
		Components: components,
	}, nil)
	if err != nil {
		slog.Error("could not queue DM", "err", err, "player_id", playerID)
	}
}

// dmAllowed reports whether a DM of this category may be sent: an absent
// settings row means every notification is on, and categories without a
// setting are always sent.
func dmAllowed(category string, settings *models.PlayerSetting) bool {
	if settings == nil {
		return true
	}

	switch category {
	case DmCategoryLevelUp:
		return settings.NotifyLevelUp
	case DmCategoryCardLevelUp:
		return settings.NotifyCardLevelUp
	case DmCategoryMarket:
		return settings.NotifyMarket
	case DmCategoryTrades:
		return settings.NotifyTrades
	case DmCategoryMissions:
		return settings.NotifyMissions
	default:
		return true
	}
}

// dmRefused reports whether Discord refused the DM for good: the player has
// closed their DMs (JSON error code 50007), or the bot no longer shares a
// guild with them (50278, e.g. they left every server or only use the bot as
// a user installed app). Retrying cannot fix either, so the caller cancels
// the job instead of letting River retry it.
func dmRefused(err error) bool {
	var restErr *rest.Error
	if !errors.As(err, &restErr) {
		return false
	}
	switch restErr.Code {
	case rest.JSONErrorCodeCannotSendMessagesToThisUser,
		rest.JSONErrorCodeCannotSendMessagesToThisUserDueToHavingNoMutualGuilds:
		return true
	}
	return false
}

// loadSettings loads a player's notification settings, or nil when they have
// no row yet.
func loadSettings(ctx context.Context, db *models.DB, playerID string) (*models.PlayerSetting, error) {
	settings, err := db.PlayerSettings.
		Where(ant.Eq(&models.PlayerSettings.PlayerID, playerID)).
		First(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return settings, nil
}

type sendDmWorker struct {
	river.WorkerDefaults[SendDmArgs]
	d Deps
}

func (w *sendDmWorker) Work(ctx context.Context, job *river.Job[SendDmArgs]) error {
	settings, err := loadSettings(ctx, w.d.DB, job.Args.PlayerID)
	if err != nil {
		return err
	}
	if !dmAllowed(job.Args.Category, settings) {
		return nil
	}

	ch, err := w.d.Discord.CreateDMChannel(snowflake.MustParse(job.Args.PlayerID))
	if err != nil {
		if dmRefused(err) {
			return river.JobCancel(err)
		}
		return err
	}

	msg := job.Args.Message
	if len(job.Args.Components) > 0 {
		msg.Components = UnmarshalComponents(job.Args.Components)
	}

	_, err = w.d.Discord.CreateMessage(ch.ID(), msg)
	if err != nil {
		slog.Error("Failed to send DM message", "err", err, "channel_id", ch.ID())
		if dmRefused(err) {
			return river.JobCancel(err)
		}
		return err
	}

	return nil
}
