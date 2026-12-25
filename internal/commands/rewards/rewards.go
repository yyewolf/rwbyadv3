package rewards

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		StarCommand(deps),
		DailyCommand(deps),
	}
}
