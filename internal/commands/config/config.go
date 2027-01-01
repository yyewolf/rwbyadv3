// Package config is the /config command: server administrators point the bot
// at an announcement channel and toggle guild-wide features.
package config

import (
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/omit"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/settings"
)

const (
	commandName        = "config"
	commandDescription = "Configure the bot in this server"
)

type configCommand struct {
	deps *deps.Deps
}

// ConfigCommand builds the /config command. It is restricted to members with
// the Manage Server permission and disabled in DMs through the registration
// below; the handlers still check the guild id.
func ConfigCommand(deps *deps.Deps) builder.Command {
	var cmd configCommand

	cmd.deps = deps

	manageGuild := discord.PermissionManageGuild

	return builder.Command{
		Menu: "Config",
		Create: discord.SlashCommandCreate{
			Name:                     commandName,
			Description:              commandDescription,
			DefaultMemberPermissions: omit.New(&manageGuild),
			Contexts:                 []discord.InteractionContextType{discord.InteractionContextTypeGuild},
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "channel",
					Description: "Set the channel where the bot posts announcements",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionChannel{
							Name:         "channel",
							Description:  "The channel for the bot's announcements",
							Required:     true,
							ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildText},
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "toggle",
					Description: "Turn a server setting on or off",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "setting",
							Description: "Which setting to change",
							Required:    true,
							Choices: []discord.ApplicationCommandOptionChoiceString{
								{Name: "Duels", Value: settings.SettingDuels},
								{Name: "Market announcements", Value: settings.SettingMarketAnnouncement},
								{Name: "Arenas", Value: settings.SettingArenas},
								{Name: "Box drops", Value: settings.SettingBoxDrops},
								{Name: "Community hunts", Value: settings.SettingHunts},
							},
						},
						discord.ApplicationCommandOptionBool{
							Name:        "enabled",
							Description: "Turn the setting on or off",
							Required:    true,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/config/channel", cmd.Channel)
			r.Command("/config/toggle", cmd.Toggle)
		},
	}
}

// Commands returns the config commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		ConfigCommand(deps),
	}
}

// guildID returns the server the interaction ran in, or nil in a DM.
func guildID(event *handler.CommandEvent) *string {
	if id := event.GuildID(); id != nil {
		s := id.String()
		return &s
	}
	return nil
}

// Channel handles /config channel.
func (cmd *configCommand) Channel(event *handler.CommandEvent) error {
	guildID := guildID(event)
	if guildID == nil {
		return event.CreateMessage(ui.Ephemeral("This command only works in a server."))
	}

	channel := event.SlashCommandInteractionData().Channel("channel")

	setting, err := cmd.deps.DB.GuildSettingFor(event.Ctx, *guildID)
	if err != nil {
		return err
	}

	channelID := channel.ID.String()
	setting.NotificationChannelID = &channelID

	if err := cmd.deps.DB.SaveGuildSetting(event.Ctx, setting); err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral("Announcement channel set."))
}

// Toggle handles /config toggle.
func (cmd *configCommand) Toggle(event *handler.CommandEvent) error {
	guildID := guildID(event)
	if guildID == nil {
		return event.CreateMessage(ui.Ephemeral("This command only works in a server."))
	}

	toggle, ok := settings.GuildToggle(event.SlashCommandInteractionData().String("setting"))
	if !ok {
		return event.CreateMessage(ui.Ephemeral("Unknown setting."))
	}

	enabled := event.SlashCommandInteractionData().Bool("enabled")

	setting, err := cmd.deps.DB.GuildSettingFor(event.Ctx, *guildID)
	if err != nil {
		return err
	}

	toggle.Set(setting, enabled)

	if err := cmd.deps.DB.SaveGuildSetting(event.Ctx, setting); err != nil {
		return err
	}

	slog.Info("guild setting changed",
		"guild_id", *guildID,
		"setting", toggle.Key,
		"enabled", enabled,
		"admin_id", event.User().ID,
	)

	if enabled {
		return event.CreateMessage(ui.Ephemeral(toggle.Label + " enabled."))
	}

	return event.CreateMessage(ui.Ephemeral(toggle.Label + " disabled."))
}
