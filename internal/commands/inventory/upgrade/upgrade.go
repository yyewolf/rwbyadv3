// Package upgrade is the /upgrade command: it launches the Activity's Forge
// screen, where the card EV minigame is played now. The chat keeps only the
// launch, and registers the engine's auto-bank workers, since the bot
// process is the one that runs job workers.
package upgrade

import (
	"fmt"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
)

const (
	commandName        = "upgrade"
	commandDescription = "Raise a card's EV with liens, one lucky push at a time"

	// upgradeCardLaunchId is the Upgrade button's route: it launches the
	// Activity's Forge on the card.
	upgradeCardLaunchId = "/upgrade-card/{card_id}/launch"
)

// LaunchButtonID is the custom id of the Upgrade button /info shows on a
// card its viewer owns: pressing it launches the Activity on the card.
func LaunchButtonID(cardID uuid.UUID) string {
	return fmt.Sprintf("/upgrade-card/%s/launch", cardID)
}

type upgradeCommand struct {
	deps *deps.Deps
}

// UpgradeCommand builds the /upgrade command. The constructor runs once per
// process (building the command list is what registers job workers, see
// RegisterRoutes), so the engine's auto-bank worker registers exactly once.
func UpgradeCommand(deps *deps.Deps) builder.Command {
	var cmd upgradeCommand

	cmd.deps = deps
	engine := upgrade.NewEngine(deps)
	upgrade.RegisterWorkers(engine)

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to upgrade ? A number, or latest.",
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(upgradeCardLaunchId, cmd.HandleLaunchButton)
		},
	}
}

// HandleCommand launches the Activity's Forge on the card the player named.
// A card that is not the caller's gets the card reference's refusal instead
// of a launch.
func (cmd *upgradeCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cardref.Find(event.Ctx, cmd.deps.DB, currentPlayer.ID, event.SlashCommandInteractionData().String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchUpgrade, GameID: &card.ID})
}

// HandleLaunchButton is the Upgrade button /info puts on a card its viewer
// owns: it launches the Activity's Forge on the card.
func (cmd *upgradeCommand) HandleLaunchButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("Sorry, this upgrade is no longer valid..."))
	}

	card, err := cmd.deps.DB.Cards.Find(event.Ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(ui.Ephemeral("Sorry, this card is gone..."))
		}
		return err
	}

	if ok, err := ui.OwnsMenu(event, card.PlayerID); !ok {
		return err
	}

	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ComponentInteraction,
		models.ActivityLaunch{Kind: models.LaunchUpgrade, GameID: &card.ID})
}
