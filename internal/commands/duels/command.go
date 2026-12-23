// Package duels is the /duel command: challenge another player, fight in the
// Activity, forfeit, and re-post an active duel.
package duels

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	eng "github.com/yyewolf/rwbyadv3/internal/duels"
)

const (
	commandName        = "duel"
	commandDescription = "Duel another player with your selected card!"

	componentIdAccept  = "/duel/{duel_id}/accept"
	componentIdDecline = "/duel/{duel_id}/decline"
	componentIdJoin    = "/duel/{duel_id}/join"

	// Messages posted before duels moved to the Activity still carry these
	// buttons.
	componentIdLegacyChoose = "/duel/{duel_id}/choose"
	componentIdLegacyPick   = "/duel/{duel_id}/pick/{choice}"
)

type duelsCommand struct {
	deps   *deps.Deps
	engine *eng.Engine
}

// Commands returns the duels command over the engine, and has the engine keep
// the duels' messages up to date. The engine is nil when only the commands'
// definitions matter.
func Commands(deps *deps.Deps, engine *eng.Engine) []builder.Command {
	if engine != nil {
		engine.SetRenderer(eng.NewRenderer(engine))
	}
	return []builder.Command{
		DuelsCommand(deps, engine),
	}
}

// DuelsCommand builds the /duel command.
func DuelsCommand(deps *deps.Deps, engine *eng.Engine) builder.Command {
	cmd := duelsCommand{deps: deps, engine: engine}

	return builder.Command{
		Menu: "Duels",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "challenge",
					Description: "Challenge another player",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionUser{
							Name:        "player",
							Description: "Who do you want to duel?",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "forfeit",
					Description: "Forfeit your active duel",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Re-post your active duel",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/duel/challenge", cmd.Challenge)
			r.Command("/duel/forfeit", cmd.Forfeit)
			r.Command("/duel/status", cmd.Status)

			r.ButtonComponent(componentIdAccept, cmd.Accept)
			r.ButtonComponent(componentIdDecline, cmd.Decline)
			r.ButtonComponent(componentIdJoin, cmd.Join)
			r.ButtonComponent(componentIdLegacyChoose, cmd.Legacy)
			r.ButtonComponent(componentIdLegacyPick, cmd.Legacy)
		},
	}
}

// friendly maps engine errors to short user-facing messages, empty when the
// error should bubble to the generic handler.
func friendly(err error) string { return eng.FriendlyError(err) }

// mention is a player mention.
func mention(playerID string) string { return fmt.Sprintf("<@%s>", playerID) }
