package rewards

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards/daily"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards/stars"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		stars.StarCommand(app),
		daily.DailyCommand(app),
	}
}
