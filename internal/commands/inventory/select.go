package inventory

import (
	"context"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	selectName        = "select"
	selectDescription = "Select a card to equip it"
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
			Name:        selectName,
			Description: selectDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to select ? A number, or latest.",
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.MenuActionItemComponent(cardMenuSelectId, cmd.HandleMenu)
		},
	}
}

// HandleMenu selects the card from the /info card menu.
func (cmd *selectCommand) HandleMenu(_ discord.MenuActionItemInteractionData, event *handler.ComponentEvent) error {
	card, err := menuCard(event, cmd.deps.DB)
	if card == nil || err != nil {
		return err
	}
	return cmd.selectCard(event.Ctx, event, card)
}

func (cmd *selectCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cardref.Find(event.Ctx, cmd.deps.DB, currentPlayer.ID, event.SlashCommandInteractionData().String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	return cmd.selectCard(event.Ctx, event, card)
}

// selectCard makes the card its owner's selected card and tells them so.
func (cmd *selectCommand) selectCard(ctx context.Context, event ui.Replier, card *models.Card) error {
	err := cmd.deps.DB.UpdatePlayer(ctx, card.PlayerID, ant.Set(&models.Players.SelectedCardID, &card.ID))
	if err != nil {
		return err
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContentf("All good, you selected : `%s`", card.FullString()).
		WithEphemeral(true),
	)
}
