package selectc

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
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
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to select ? A number, or latest.",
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

	ref, err := cardref.Parse(event.SlashCommandInteractionData().String("card"))
	if err != nil || ref.Number < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a card with a number greater than 0...").
			WithEphemeral(true),
		)
	}

	card, err := cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, ref)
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
