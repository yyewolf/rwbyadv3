package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/admin"
	"github.com/yyewolf/rwbyadv3/internal/commands/boxes"
	"github.com/yyewolf/rwbyadv3/internal/commands/bugs"
	"github.com/yyewolf/rwbyadv3/internal/commands/config"
	"github.com/yyewolf/rwbyadv3/internal/commands/duels"
	"github.com/yyewolf/rwbyadv3/internal/commands/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/commands/general"
	"github.com/yyewolf/rwbyadv3/internal/commands/grimm"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory"
	"github.com/yyewolf/rwbyadv3/internal/commands/market"
	"github.com/yyewolf/rwbyadv3/internal/commands/missions"
	"github.com/yyewolf/rwbyadv3/internal/commands/preprod"
	"github.com/yyewolf/rwbyadv3/internal/commands/rewards"
	"github.com/yyewolf/rwbyadv3/internal/commands/roleplay"
	"github.com/yyewolf/rwbyadv3/internal/commands/shop"
	"github.com/yyewolf/rwbyadv3/internal/commands/system"
	"github.com/yyewolf/rwbyadv3/internal/commands/trades"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	duelengine "github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

var menus = []builder.Menu{
	{Name: "General", Emoji: discord.Emoji{Name: "💻"}},
	{Name: "Inventory", Emoji: discord.Emoji{Name: "💼"}},
	{Name: "Market", Emoji: discord.Emoji{Name: "🛒"}},
	{Name: "Trades", Emoji: discord.Emoji{Name: "🔁"}},
	{Name: "Shop", Emoji: discord.Emoji{Name: "🛍️"}},
	{Name: "Boxes", Emoji: discord.Emoji{Name: "📦"}},
	{Name: "Dungeons", Emoji: discord.Emoji{Name: "🏰"}},
	{Name: "Duels", Emoji: discord.Emoji{Name: "⚔️"}},
	{Name: "Grimm", Emoji: discord.Emoji{Name: "🐺"}},
	{Name: "Missions", Emoji: discord.Emoji{Name: "🗺️"}},
	{Name: "Rewards", Emoji: discord.Emoji{Name: "🎁"}},
	{Name: "Roleplay", Emoji: discord.Emoji{Name: "🎭"}},
	{Name: "Config", Emoji: discord.Emoji{Name: "⚙️"}},
	{Name: "Admin", Emoji: discord.Emoji{Name: "🛡️"}},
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

// Engines are the fight engines the commands play on. The process has one of
// each; both are nil when the commands are only listed, not run.
type Engines struct {
	Duels *duelengine.Engine
	Grimm *pve.Engine
}

// Commands assembles every command. help cannot import this package (cycle),
// so it receives closures over the assembled list and the active menus.
func Commands(deps *deps.Deps, engines Engines) []builder.Command {
	var cmds []builder.Command

	cmds = append(cmds, general.Commands(
		deps,
		func() []builder.Command { return cmds },
		func() []builder.Menu { return activeMenus(cmds) },
	)...)
	cmds = append(cmds, inventory.Commands(deps)...)
	cmds = append(cmds, market.Commands(deps)...)
	cmds = append(cmds, trades.Commands(deps)...)
	cmds = append(cmds, shop.Commands(deps)...)
	cmds = append(cmds, boxes.Commands(deps)...)
	cmds = append(cmds, dungeons.Commands(deps)...)
	cmds = append(cmds, duels.Commands(deps, engines.Duels)...)
	cmds = append(cmds, grimm.Commands(deps, engines.Grimm)...)
	cmds = append(cmds, missions.Commands(deps)...)
	cmds = append(cmds, rewards.Commands(deps)...)
	cmds = append(cmds, roleplay.Commands(deps)...)
	cmds = append(cmds, config.Commands(deps)...)
	cmds = append(cmds, admin.Commands(deps)...)
	cmds = append(cmds, system.Commands(deps)...)
	cmds = append(cmds, bugs.Commands(deps)...)

	if deps.Config.Mode != values.Prod {
		cmds = append(cmds, preprod.Commands(deps)...)
	}

	return cmds
}

// RegisterRoutes builds every command and mounts its handlers on r. Call it
// once, before the gateway opens: building a command registers its job
// workers, which River refuses to take twice. Sync then tells Discord.
func RegisterRoutes(deps *deps.Deps, engines Engines, r *handler.Mux) []builder.Command {
	cmds := Commands(deps, engines)

	for _, cmd := range cmds {
		if cmd.Handler != nil {
			r.Command("/"+cmd.Create.Name, cmd.Handler)
		}
		if cmd.Register != nil {
			cmd.Register(r)
		}
	}

	return cmds
}
