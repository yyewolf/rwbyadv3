package info

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "info"
	commandDescription = "Get information about a card in your inventory"
)

type infoCommand struct {
	app interfaces.App
}

func InfoCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd infoCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				app,
				cmd.HandleCommand,
				builder.WithPlayer(),
				builder.WithPlayerSelectedCard(),
			))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionInt{
					Name:        "card",
					Description: "Which card do you want to select ?",
					MinValue:    utils.Optional(0),
				},
			},
		}),
	)
}

func (cmd *infoCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	var err error
	var infoCard *models.Card
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	want := event.SlashCommandInteractionData().Int("card")

	if want >= 1 {
		infoCard, err = models.WithCardDetails(cmd.app.Db().PlayerCards(currentPlayer.ID)).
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
			return utils.CommandError(logger, event, err)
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
