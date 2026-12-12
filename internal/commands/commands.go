package commands

import (
	"log/slog"
	"os"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/boxes"
	"github.com/yyewolf/rwbyadv3/internal/commands/bugs"
	"github.com/yyewolf/rwbyadv3/internal/commands/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/commands/general"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory"
	"github.com/yyewolf/rwbyadv3/internal/commands/market"
	"github.com/yyewolf/rwbyadv3/internal/commands/preprod"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards"
	"github.com/yyewolf/rwbyadv3/internal/commands/system"
	"github.com/yyewolf/rwbyadv3/internal/commands/trades"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

func RegisterCommands(app interfaces.App) *builder.MenuStore {
	ms := builder.NewMenuStore(app)

	general.NewMenu(ms, app)
	inventory.NewMenu(ms, app)
	market.NewMenu(ms, app)
	trades.NewMenu(ms, app)
	boxes.NewMenu(ms, app)
	dungeons.NewMenu(ms, app)
	rewards.NewMenu(ms, app)
	system.NewMenu(ms, app)
	bugs.NewMenu(ms, app)

	if app.Config().Mode != values.Prod {
		preprod.NewMenu(ms, app)
	}

	createCommands, err := ms.RegisterCommands()
	if err != nil {
		slog.Error("Couldn't load commands", "err", err)
		os.Exit(1)
	}

	_, err = app.Client().Rest.SetGlobalCommands(
		app.Client().ApplicationID,
		createCommands,
	)
	if err != nil {
		slog.Error("couldn't register commands", "err", err)
	}

	return ms
}
