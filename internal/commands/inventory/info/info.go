package info

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	buffcmd "github.com/yyewolf/rwbyadv3/internal/commands/inventory/buff"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	upgradecmd "github.com/yyewolf/rwbyadv3/internal/commands/inventory/upgrade"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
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
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to see ? A number, or latest.",
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *infoCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}

	ref, err := cardref.Parse(event.SlashCommandInteractionData().String("card"))
	if err != nil {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("I did not understand the card number you sent...").
			WithEphemeral(true),
		)
	}

	var infoCard *models.Card

	switch {
	case ref.Empty(), ref.Number < 1:
		// No card given: show the selected card, as before.
		if currentPlayer.SelectedCard == nil {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You need to select a card first, use `/select` command.").
				WithEphemeral(true),
			)
		}

		infoCard = currentPlayer.SelectedCard
	default:
		infoCard, err = cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, ref)
		if err != nil {
			if models.IsNotFound(err) {
				return event.CreateMessage(discord.NewMessageCreate().
					WithContent("Sorry, you do not have a card with this number...").
					WithEphemeral(true),
				)
			}
			return err
		}
	}

	files, embed, component := infoCard.Message()

	// Grimm cards are labelled as such wherever they show up.
	if infoCard.IsGrimm() {
		embed.Title = "🐺 " + embed.Title
	}

	message := discord.NewMessageCreate().
		WithFiles(files).
		AddEmbeds(embed)

	if component != nil {
		message = message.WithComponents(component)
	}

	// The Upgrade button launches the Activity's Forge on the card and the
	// Buff button opens the buff view; only the card's owner gets them.
	if infoCard.PlayerID == currentPlayer.ID {
		message = message.AddActionRow(
			discord.NewPrimaryButton("Upgrade", upgradecmd.LaunchButtonID(infoCard.ID)),
			discord.NewPrimaryButton("Buff", buffcmd.ViewButtonID(infoCard.ID)),
		)
	}

	return event.CreateMessage(message)
}
