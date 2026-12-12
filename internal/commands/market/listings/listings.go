package listings

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "listings"
	commandDescription = "Listings"

	componentId            = "listings/{player_id}/{page}/{action}"
	componentActionPrev    = "prev"
	componentActionRefresh = "refresh"
	componentActionNext    = "next"
)

type listingsCommand struct {
	app interfaces.App
}

func ListingsCommand(app interfaces.App) builder.Command {
	var cmd listingsCommand

	cmd.app = app

	return builder.Command{
		Menu: "Market",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "add",
					Description: "Add a listing to the market",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "card",
							Description: "Which card do you want to sell ?",
							MinValue:    utils.Optional(0),
							Required:    true,
						},
						discord.ApplicationCommandOptionInt{
							Name:        "price",
							Description: "At what price do you wish to sell it ?",
							MinValue:    utils.Optional(1),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "list",
					Description: "List all the listings in the market",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "remove",
					Description: "Remove a listing from the market",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "card",
							Description: "Which card do you want to remove from the market ?",
							MinValue:    utils.Optional(0),
							Required:    true,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/listings/add", cmd.AddListing)
			r.Command("/listings/remove", cmd.RemoveListing)
			r.Command("/listings/list", cmd.GetListings)
			r.ButtonComponent("/"+componentId, cmd.HandleGetListingsInteraction)
		},
	}
}
