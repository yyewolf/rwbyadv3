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
							Description: "Who to trade with",
							Required:    false,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/trades/start", cmd.Start)

			r.ButtonComponent(componentIdOpen, cmd.Open)
			r.ButtonComponent(componentIdLegacyAccept, cmd.Legacy)
			r.ButtonComponent(componentIdLegacyDecline, cmd.Legacy)
		},
	}
}

// Commands returns the trades commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		TradesCommand(deps),
	}
}
