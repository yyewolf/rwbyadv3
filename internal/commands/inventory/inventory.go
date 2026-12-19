package inventory

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/buff"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/compare"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/info"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/remove"
	selectc "github.com/yyewolf/rwbyadv3/internal/commands/inventory/select"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/upgrade"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

const (
	commandName        = "inventory"
	commandDescription = "Check your inventory!"

	// componentId carries the filters between pages, as one custom id
	// segment: the none marker, an encoded filter set, or a store key.
	componentId = "inventory/{player_id}/{page}/{filters}/{action}"

	// legacyComponentId is what inventory messages sent before the filters
	// carry: no filter segment at all.
	legacyComponentId = "inventory/{player_id}/{page}/{action}"

	maxCustomIDLength = 100
)

type inventoryCommand struct {
	deps *deps.Deps

	paginator paginator
}

// Commands returns the inventory commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		InventoryCommand(deps),
		selectc.SelectCommand(deps),
		info.InfoCommand(deps),
		compare.CompareCommand(deps),
		upgrade.UpgradeCommand(deps),
		buff.BuffCommand(deps),
		remove.RemoveCommand(deps),
		FavoriteCommand(deps),
	}
}

func InventoryCommand(deps *deps.Deps) builder.Command {
	var cmd inventoryCommand

	cmd.deps = deps
	cmd.paginator = paginator{store: NewFiltersStore(filtersStoreTTL)}

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "name",
					Description: "Only show cards whose name contains this",
				},
				discord.ApplicationCommandOptionString{
					Name:        "type",
					Description: "Only show cards of this kind",
					Choices: []discord.ApplicationCommandOptionChoiceString{
						{Name: "Characters", Value: string(KindCharacters)},
						{Name: "Grimm", Value: string(KindGrimm)},
					},
				},
				discord.ApplicationCommandOptionInt{
					Name:        "rarity",
					Description: "Only show cards of this rarity",
					Choices: []discord.ApplicationCommandOptionChoiceInt{
						{Name: "Common", Value: 0},
						{Name: "Uncommon", Value: 1},
						{Name: "Rare", Value: 2},
						{Name: "Very Rare", Value: 3},
						{Name: "Legendary", Value: 4},
						{Name: "Collector", Value: 5},
					},
				},
				discord.ApplicationCommandOptionInt{
					Name:        "min_level",
					Description: "Only show cards of at least this level",
					MinValue:    new(0),
				},
				discord.ApplicationCommandOptionBool{
					Name:        "favorites",
					Description: "Only show your favorite cards",
				},
			},
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			// Patterns match a prefix, so the legacy pattern would swallow
			// custom ids that carry filters: register it first.
			r.ButtonComponent("/"+componentId, cmd.paginator.turn(deps, inventoryView, nil))
			r.ButtonComponent("/"+legacyComponentId, cmd.paginator.turn(deps, inventoryView, nil))
		},
	}
}

func (cmd *inventoryCommand) HandleCommand(event *handler.CommandEvent) error {
	return cmd.paginator.show(cmd.deps, inventoryView, event, filtersFromOptions(event.SlashCommandInteractionData()))
}
