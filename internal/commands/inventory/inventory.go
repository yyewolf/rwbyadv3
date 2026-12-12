package inventory

import (
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/info"
	selectc "github.com/yyewolf/rwbyadv3/internal/commands/inventory/select"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "inventory"
	commandDescription = "Check your inventory!"

	componentId            = "inventory/{player_id}/{page}/{action}"
	componentActionPrev    = "prev"
	componentActionRefresh = "refresh"
	componentActionNext    = "next"
)

type inventoryCommand struct {
	app interfaces.App
}

// Commands returns the inventory commands.
func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		InventoryCommand(app),
		selectc.SelectCommand(app),
		info.InfoCommand(app),
	}
}

func InventoryCommand(app interfaces.App) builder.Command {
	var cmd inventoryCommand

	cmd.app = app

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent("/"+componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *inventoryCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID, models.WithCards)
	if err != nil {
		return err
	}

	username := event.User().Username
	if event.User().GlobalName != nil {
		username = *event.User().GlobalName
	}

	embed, components, err := cmd.generator(username, currentPlayer, 0)
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(components),
	)
}

func (cmd *inventoryCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	action := event.Vars["action"]
	page, _ := strconv.Atoi(event.Vars["page"])

	event.DeferUpdateMessage()
	if playerID != event.User().ID.String() {
		return nil
	}

	switch action {
	case componentActionNext:
		page++
	case componentActionPrev:
		page--
	default:
	}

	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID, models.WithCards)
	if err != nil {
		return err
	}

	username := event.User().Username
	if event.User().GlobalName != nil {
		username = *event.User().GlobalName
	}

	embed, components, err := cmd.generator(username, currentPlayer, page)
	if err != nil {
		return err
	}

	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(embed).
			AddComponents(components),
	)
	return err
}
