package trades

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

const (
	commandName        = "trades"
	commandDescription = "Trades"

	componentId           = "trades/{trade_id}/{action}"
	componentActionAccept = "accept"
	componentActionDeny   = "deny"
)

type tradesCommand struct {
	deps *deps.Deps
}

func TradesCommand(deps *deps.Deps) builder.Command {
	var cmd tradesCommand

	cmd.deps = deps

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
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		TradesCommand(deps),
	}
}
