package general

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/badges"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/begin"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/help"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/invite"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/play"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/profile"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/settings"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/stats"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// Commands returns the general commands. help cannot import internal/commands
// (import cycle), so the command list and the menus registry are injected as
// closures and read lazily on the first /help.
func Commands(deps *deps.Deps, commands func() []builder.Command, menus func() []builder.Menu) []builder.Command {
	return []builder.Command{
		help.HelpCommand(deps, commands, menus),
		play.PlayCommand(deps),
		profile.ProfileCommand(deps),
		begin.BeginCommand(deps),
		badges.BadgesCommand(deps),
		settings.SettingsCommand(deps),
		stats.StatsCommand(deps),
		invite.InviteCommand(deps),
	}
}
