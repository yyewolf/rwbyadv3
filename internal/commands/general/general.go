package general

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/begin"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/help"
	"github.com/yyewolf/rwbyadv3/internal/commands/general/profile"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

// Commands returns the general commands. help cannot import internal/commands
// (import cycle), so the command list and the menus registry are injected as
// closures and read lazily on the first /help.
func Commands(app interfaces.App, commands func() []builder.Command, menus func() []builder.Menu) []builder.Command {
	return []builder.Command{
		help.HelpCommand(app, commands, menus),
		profile.ProfileCommand(app),
		begin.BeginCommand(app),
	}
}
