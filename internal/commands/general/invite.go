// Package invite is the /invite command: the link to add the bot to a
// server.
package general

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
)

const (
	inviteName        = "invite"
	inviteDescription = "Invite me somewhere else!"
)

type inviteCommand struct {
	deps *deps.Deps
}

// InviteCommand builds the /invite command.
func InviteCommand(deps *deps.Deps) builder.Command {
	var cmd inviteCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        inviteName,
			Description: inviteDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// inviteCommands returns the invite commands.
func inviteCommands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		InviteCommand(deps),
	}
}

// inviteURL builds the bot's OAuth2 invite URL for an application id.
func inviteURL(applicationID string) string {
	return fmt.Sprintf(
		"https://discord.com/oauth2/authorize?client_id=%s&scope=bot+applications.commands",
		applicationID,
	)
}

func (cmd *inviteCommand) HandleCommand(event *handler.CommandEvent) error {
	embed := discord.NewEmbed().
		WithTitle("Invite :").
		WithDescription("Help me visit more servers!").
		WithColor(cmd.deps.Config.App.BotColor).
		WithEmbedFooter(cmd.deps.Footer())

	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(embed).
		AddComponents(
			discord.NewActionRow(
				discord.NewLinkButton("Invite", inviteURL(cmd.deps.Client.ApplicationID.String())),
			),
		)))
}
