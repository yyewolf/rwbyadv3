package rewards

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards/daily"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards/stars"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		stars.StarCommand(deps),
		daily.DailyCommand(deps),
	}
}
