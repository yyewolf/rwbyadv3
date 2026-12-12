package commands

import (
	"log/slog"

	"github.com/disgoorg/disgo/discord"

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

var menus = []builder.Menu{
	{Name: "General", Emoji: discord.Emoji{Name: "💻"}},
	{Name: "Inventory", Emoji: discord.Emoji{Name: "💼"}},
	{Name: "Market", Emoji: discord.Emoji{Name: "🛒"}},
	{Name: "Trades", Emoji: discord.Emoji{Name: "🔁"}},
	{Name: "Boxes", Emoji: discord.Emoji{Name: "📦"}},
	{Name: "Dungeons", Emoji: discord.Emoji{Name: "🏰"}},
	{Name: "Rewards", Emoji: discord.Emoji{Name: "🎁"}},
	{Name: "System", Emoji: discord.Emoji{Name: "🔧"}},
	{Name: "Bugs", Emoji: discord.Emoji{Name: "🐞"}},
	{Name: "Preprod", Emoji: discord.Emoji{Name: "👨‍🔧"}},
}

// activeMenus filters the menus registry down to the menus that actually own
// at least one command in the assembled list, preserving registry order.
func activeMenus(all []builder.Command) []builder.Menu {
	var active []builder.Menu
	for _, menu := range menus {
		for _, cmd := range all {
			if cmd.Menu == menu.Name {
				active = append(active, menu)
				break
			}
		}
	}
	return active
}

// Commands assembles every command. help cannot import this package (cycle),
// so it receives closures over the assembled list and the active menus.
func Commands(app interfaces.App) []builder.Command {
	var cmds []builder.Command

	cmds = append(cmds, general.Commands(
		app,
		func() []builder.Command { return cmds },
		func() []builder.Menu { return activeMenus(cmds) },
	)...)
	cmds = append(cmds, inventory.Commands(app)...)
	cmds = append(cmds, market.Commands(app)...)
	cmds = append(cmds, trades.Commands(app)...)
	cmds = append(cmds, boxes.Commands(app)...)
	cmds = append(cmds, dungeons.Commands(app)...)
	cmds = append(cmds, rewards.Commands(app)...)
	cmds = append(cmds, system.Commands(app)...)
	cmds = append(cmds, bugs.Commands(app)...)

	if app.Config().Mode != values.Prod {
		cmds = append(cmds, preprod.Commands(app)...)
	}

	return cmds
}

func RegisterCommands(app interfaces.App) []builder.Command {
	cmds := Commands(app)

	r := app.Handler()
	for _, cmd := range cmds {
		if cmd.Handler != nil {
			r.Command("/"+cmd.Create.Name, cmd.Handler)
		}
		if cmd.Register != nil {
			cmd.Register(r)
		}
	}

	creates := make([]discord.ApplicationCommandCreate, 0, len(cmds))
	for _, cmd := range cmds {
		creates = append(creates, cmd.Create)
	}

	if _, err := app.Client().Rest.SetGlobalCommands(
		app.Client().ApplicationID,
		creates,
	); err != nil {
		slog.Error("couldn't register commands", "err", err)
	}

	return cmds
}
