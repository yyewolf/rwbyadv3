// Package grimm is the /grimm command: start or resume a solo Grimm fight,
// flee, and find the active one. The fights play in the Activity.
package grimm

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	pve "github.com/yyewolf/rwbyadv3/internal/pve"
)

const (
	commandName        = "grimm"
	commandDescription = "Fight a Grimm with your selected card!"

	componentIdArenaJoin = "/grimm/arena/join/{arena_id}"
)

type grimmCommand struct {
	deps *deps.Deps
}

// Commands returns the grimm command.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		GrimmCommand(deps),
	}
}

// GrimmCommand builds the /grimm command.
func GrimmCommand(deps *deps.Deps) builder.Command {
	var cmd grimmCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Grimm",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "fight",
					Description: "Send your selected card against a random Grimm",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "flee",
					Description: "Flee your active fight",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Find your active fight",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/grimm/fight", cmd.Fight)
			r.Command("/grimm/flee", cmd.Flee)
			r.Command("/grimm/status", cmd.Status)

			r.ButtonComponent(componentIdArenaJoin, cmd.ArenaJoin)
		},
	}
}

// engine is the shared PvE engine, nil when the app did not build one.
func (cmd *grimmCommand) engine() *pve.Engine { return pve.Current() }

// Fight handles /grimm fight: it starts a solo fight against a random
// Grimm, or returns the one the player already has.
func (cmd *grimmCommand) Fight(event *handler.CommandEvent) error {
	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ui.Ephemeral("The fights are not ready yet."))
	}

	f, _, err := e.StartSolo(event.Ctx, event.User().ID.String())
	if err != nil {
		if msg := pve.Friendly(err); msg != "" {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		return err
	}

	// The launch opens the Activity on this fight, ahead of the player's
	// duel or dungeon run.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchGrimm, GameID: &f.ID})
}

// Flee handles /grimm flee.
func (cmd *grimmCommand) Flee(event *handler.CommandEvent) error {
	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ui.Ephemeral("The fights are not ready yet."))
	}

	open, err := e.OpenSolo(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil {
		return event.CreateMessage(ui.Ephemeral("You have no active fight."))
	}

	if err := e.Flee(event.Ctx, event.User().ID.String()); err != nil {
		if msg := pve.Friendly(err); msg != "" {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		return err
	}

	return event.CreateMessage(ui.Ephemeral("You fled the fight."))
}

// Status handles /grimm status: it finds the player's active solo fight.
func (cmd *grimmCommand) Status(event *handler.CommandEvent) error {
	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ui.Ephemeral("The fights are not ready yet."))
	}

	open, err := e.OpenSolo(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil {
		return event.CreateMessage(ui.Ephemeral("You have no fight in progress."))
	}

	// The launch opens the Activity on the fight, ahead of the player's
	// duel or dungeon run.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchGrimm, GameID: &open.ID})
}
