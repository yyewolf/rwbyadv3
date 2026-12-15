// Package announce posts guild-visible messages to a server's announcement
// channel, when the server turned them on and set one. Errors are logged and
// dropped: an announcement must never fail the action behind it.
package announce

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Sender posts a message to a channel. The bot's REST client is one; tests
// use a fake.
type Sender interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// Settings loads a server's configuration. *models.DB is one; tests use a
// fake.
type Settings interface {
	GuildSettingFor(ctx context.Context, guildID string) (*models.GuildSetting, error)
}

// Market posts a market announcement to the guild's announcement channel,
// when that guild turned market announcements on and set one. A nil guild
// (an auction started from a DM) gets nothing. The message always goes out
// with no allowed mentions, and every error is logged, never returned.
func Market(ctx context.Context, d *deps.Deps, guildID *string, msg discord.MessageCreate) {
	if d == nil || d.Client == nil || guildID == nil || *guildID == "" {
		return
	}

	post(ctx, d.Client.Rest, d.DB, *guildID, msg)
}

// post resolves the channel from the guild's settings and sends the message
// there; every failure is logged and swallowed.
func post(ctx context.Context, sender Sender, settings Settings, guildID string, msg discord.MessageCreate) {
	setting, err := settings.GuildSettingFor(ctx, guildID)
	if err != nil {
		slog.Error("could not load the guild settings for an announcement", "err", err, "guild_id", guildID)
		return
	}

	// The server asked for nothing: announcements are off, or no channel
	// was set.
	if !setting.MarketAnnouncements ||
		setting.NotificationChannelID == nil || *setting.NotificationChannelID == "" {
		return
	}

	channelID, err := snowflake.Parse(*setting.NotificationChannelID)
	if err != nil {
		slog.Error("could not parse the announcement channel", "err", err, "guild_id", guildID)
		return
	}

	// A public post that never pings anyone.
	msg = msg.WithAllowedMentions(&discord.AllowedMentions{})

	if _, err := sender.CreateMessage(channelID, msg, rest.WithCtx(ctx)); err != nil {
		slog.Error("could not post a market announcement", "err", err, "guild_id", guildID)
	}
}
