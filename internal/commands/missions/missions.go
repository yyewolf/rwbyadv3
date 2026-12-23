// Package missions is the /mission and /hunt commands over internal/missions.
package missions

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/missions"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandNameMission = "mission"
	commandNameHunt    = "hunt"

	missionDescription = "Send a card on a mission"
	huntDescription    = "Send a card on a hunt, longer but riskier"
)

type expeditionCommands struct {
	deps *deps.Deps
}

// Commands returns the /mission and /hunt commands.
func Commands(deps *deps.Deps) []builder.Command {
	cmd := expeditionCommands{deps: deps}

	return []builder.Command{
		cmd.command(commandNameMission, missionDescription, models.ExpeditionMission),
		cmd.command(commandNameHunt, huntDescription, models.ExpeditionHunt),
	}
}

func (cmd *expeditionCommands) command(name, description string, kind models.ExpeditionKind) builder.Command {
	return builder.Command{
		Menu: "Missions",
		Create: discord.SlashCommandCreate{
			Name:        name,
			Description: description,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "start",
					Description: "Starts it with a card of your inventory.",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "card",
							Description: "Which card do you want to send ? A number, or latest.",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Check your current missions and hunts.",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/"+name+"/start", cmd.start(kind))
			r.Command("/"+name+"/status", cmd.status)
		},
	}
}

// start sends a card away: the card becomes unavailable for the duration and
// an end job is scheduled for when it comes back.
func (cmd *expeditionCommands) start(kind models.ExpeditionKind) handler.CommandHandler {
	return func(event *handler.CommandEvent) error {
		currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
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

		expedition, flavor, err := missions.Start(event.Ctx, cmd.deps, currentPlayer, card, kind)
		if msg, ok := missions.StartRefusal(err, kind); ok {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		if err != nil {
			return err
		}

		return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Your card left on a **%s** %s, it will be back <t:%d:R>.", flavor.Title, kind, expedition.EndsAt.Unix())))
	}
}

// status shows the active mission and hunt, with when they come back.
func (cmd *expeditionCommands) status(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	expeditions, err := missions.Active(event.Ctx, cmd.deps.DB, currentPlayer.ID)
	if err != nil {
		return err
	}

	if len(expeditions) == 0 {
		return event.CreateMessage(ui.Ephemeral("You have no expedition in progress."))
	}

	lines := make([]string, 0, len(expeditions))
	for _, expedition := range expeditions {
		lines = append(lines, fmt.Sprintf(
			"%s : `%s`, back <t:%d:R>.",
			missions.Title(expedition),
			expedition.Card.PartialString(),
			expedition.EndsAt.Unix(),
		))
	}

	return event.CreateMessage(ui.Ephemeral(utils.Joinln(lines...)))
}
