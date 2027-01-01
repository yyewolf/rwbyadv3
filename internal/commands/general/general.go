package general

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// Commands returns the general commands. help cannot import internal/commands
// (import cycle), so the command list and the menus registry are injected as
// closures and read lazily on the first /help.
func Commands(deps *deps.Deps, commands func() []builder.Command, menus func() []builder.Menu) []builder.Command {
	return []builder.Command{
		HelpCommand(deps, commands, menus),
		PlayCommand(deps),
		ProfileCommand(deps),
		BeginCommand(deps),
		BadgesCommand(deps),
		SettingsCommand(deps),
		StatsCommand(deps),
		InviteCommand(deps),
		EventCommand(deps),
	}
}
