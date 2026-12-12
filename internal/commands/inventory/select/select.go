package selectc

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
	commandName        = "select"
	commandDescription = "Select a card to equip it"
)

type selectCommand struct {
	deps *deps.Deps
}

func SelectCommand(deps *deps.Deps) builder.Command {
	var cmd selectCommand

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
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *selectCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a card with a number greater than 0...").
			WithEphemeral(true),
		)
	}

	card, err := cmd.deps.DB.PlayerCards(currentPlayer.ID).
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

	err = cmd.deps.DB.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, &card.ID))
	if err != nil {
		return err
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContentf("All good, you selected : `%s`", card.FullString()).
		WithEphemeral(true),
	)
}
