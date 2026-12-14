package open

import (
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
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

func (cmd *openCommand) HandleCommand(event *handler.CommandEvent) error {
	if err := lootbox.SetIntent(event.Ctx, cmd.deps.DB, event.User().ID.String(), intentChannel(event), time.Now()); err != nil {
		return err
	}

	return event.LaunchActivity()
}

// intentChannel is the channel a pull should be announced in: the channel
// /open ran in. A DM has no guild, so nothing gets announced.
func intentChannel(event *handler.CommandEvent) string {
	if event.GuildID() == nil {
		return ""
	}
	return event.Channel().ID().String()
}
