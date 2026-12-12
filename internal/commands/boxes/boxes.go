package boxes

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/boxes/open"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		open.OpenCommand(app),
	}
}
