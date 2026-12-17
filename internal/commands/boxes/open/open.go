package open

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "open"
	commandDescription = "Open a lootbox"
)

type openCommand struct {
	deps *deps.Deps
}

func OpenCommand(deps *deps.Deps) builder.Command {
	var cmd openCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Boxes",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// HandleCommand launches the Activity on the boxes view. The launch keeps
// the channel /open ran in, for the pull announcements.
func (cmd *openCommand) HandleCommand(event *handler.CommandEvent) error {
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchBoxes})
}
