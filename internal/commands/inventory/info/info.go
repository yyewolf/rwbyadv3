package info

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "info"
	commandDescription = "Get information about a card in your inventory"
)

type infoCommand struct {
	deps *deps.Deps
}

func InfoCommand(deps *deps.Deps) builder.Command {
	var cmd infoCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionInt{
					Name:        "card",
					Description: "Which card do you want to select ?",
					MinValue:    utils.Optional(0),
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *infoCommand) HandleCommand(event *handler.CommandEvent) error {
	var err error
	var infoCard *models.Card

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}

	want := event.SlashCommandInteractionData().Int("card")

	if want >= 1 {
		infoCard, err = models.WithCardDetails(cmd.deps.DB.PlayerCards(currentPlayer.ID)).
			Where(ant.Eq(&models.Cards.Available, true)).
			Offset(want - 1).
			First(event.Ctx)
		if err != nil {
			if models.IsNotFound(err) {
				return event.CreateMessage(discord.NewMessageCreate().
					WithContent("Sorry, you do not have a card with this number...").
					WithEphemeral(true),
				)
			}
			return err
		}
	} else {
		if currentPlayer.SelectedCard == nil {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You need to select a card first, use `/select` command.").
				WithEphemeral(true),
			)
		}

		infoCard = currentPlayer.SelectedCard
	}

	files, embed, component := infoCard.Message()

	message := discord.NewMessageCreate().
		WithFiles(files).
		AddEmbeds(embed)

	if component != nil {
		message = message.WithComponents(component)
	}

	return event.CreateMessage(message)
}
