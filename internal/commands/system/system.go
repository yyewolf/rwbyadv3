package system

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/system/ping"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		ping.PingCommand(app),
	}
}
