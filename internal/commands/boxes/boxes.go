package boxes

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/boxes/open"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		open.OpenCommand(deps),
	}
}
