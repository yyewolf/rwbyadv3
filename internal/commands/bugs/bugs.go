package bugs

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/bugs/report"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		report.ReportCommand(app),
	}
}
