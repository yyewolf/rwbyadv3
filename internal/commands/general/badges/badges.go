// Package badges is the /badges command: the badges a player holds, one
// field each, counted as earned badges out of the registry's total. Another
// player's badges are public, like their profile.
package badges

import (
	"errors"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "badges"
	commandDescription = "Displays your badges"
)

type badgesCommand struct {
	deps *deps.Deps
}

// BadgesCommand builds the /badges command.
func BadgesCommand(deps *deps.Deps) builder.Command {
	var cmd badgesCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionUser{
					Name:        "user",
					Description: "Whose badges to see (yours by default)",
					Required:    false,
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *badgesCommand) HandleCommand(event *handler.CommandEvent) error {
	target := event.User()
	if other, ok := event.SlashCommandInteractionData().OptUser("user"); ok {
		target = other
	}

	if _, err := cmd.deps.DB.LoadPlayer(event.Ctx, target.ID); err != nil {
		if errors.Is(err, models.ErrNoPlayer) && target.ID != event.User().ID {
			return event.CreateMessage(ephemeral(target.Mention() + " has not started their adventure yet."))
		}

		// The caller without a player gets the middleware's usual reply;
		// anything else is a real error.
		return err
	}

	held, err := badges.ForPlayer(event.Ctx, cmd.deps.DB, target.ID.String())
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(cmd.generator(held, target)),
	)
}

// ephemeral is a short ephemeral message.
func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}
