package trades

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

const (
	commandName        = "trades"
	commandDescription = "Trades"

	componentId           = "trades/{trade_id}/{action}"
	componentActionAccept = "accept"
	componentActionDeny   = "deny"
)

type tradesCommand struct {
	app interfaces.App
}

func TradesCommand(app interfaces.App) builder.Command {
	var cmd tradesCommand

	cmd.app = app

	return builder.Command{
		Menu: "Trades",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "start",
					Description: "Start a trade",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionUser{
							Name:        "with",
							Description: "Which card do you want to sell ?",
							Required:    true,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/trades/start", cmd.Start)

			// r.ButtonComponent("/"+componentId, cmd.HandleInteraction)
		},
	}
}

// Commands returns the trades commands.
func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		TradesCommand(app),
	}
}
