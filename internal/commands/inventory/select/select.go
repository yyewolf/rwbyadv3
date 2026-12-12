package selectc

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
	commandName        = "select"
	commandDescription = "Select a card to equip it"
)

type selectCommand struct {
	app interfaces.App
}

func SelectCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd selectCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				app,
				cmd.HandleCommand,
				builder.WithPlayer(),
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
					Required:    true,
				},
			},
		}),
	)
}

func (cmd *selectCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a card with a number greater than 0...").
			WithEphemeral(true),
		)
	}

	card, err := cmd.app.Db().PlayerCards(currentPlayer.ID).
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

	err = cmd.app.Db().UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, &card.ID))
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContentf("All good, you selected : `%s`", card.FullString()).
		WithEphemeral(true),
	)
}
