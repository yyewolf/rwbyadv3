package play

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "play"
	commandDescription = "Open the game's Activity on its Home screen"
)

type playCommand struct {
	deps *deps.Deps
}

func PlayCommand(deps *deps.Deps) builder.Command {
	var cmd playCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// HandleCommand launches the Activity on Home. The home launch names no
// game, so the Activity lands where it does with no launch at all; it is
// recorded anyway so it replaces an older launch of the player in the same
// instance, which would otherwise land on that launch's screen.
func (cmd *playCommand) HandleCommand(event *handler.CommandEvent) error {
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchHome})
}
