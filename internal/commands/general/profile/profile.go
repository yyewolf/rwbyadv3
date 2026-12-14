package profile

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "profile"
	commandDescription = "Displays your profile"
)

type profileCommand struct {
	deps *deps.Deps
}

func ProfileCommand(deps *deps.Deps) builder.Command {
	var cmd profileCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *profileCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID,
		models.WithCards,
		models.WithGithubStars,
		models.WithSelectedCard,
		models.WithLootBoxes,
		models.WithLimits,
	)
	if err != nil {
		return err
	}

	held, err := badges.ForPlayer(event.Ctx, cmd.deps.DB, currentPlayer.ID)
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(cmd.generator(currentPlayer, held, event.User())),
	)
}
