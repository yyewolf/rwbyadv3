// Package upgrade is the /upgrade command and its buttons: the chat side of
// the card EV minigame, run by internal/upgrade's engine.
package upgrade

import (
	"errors"
	"fmt"
	"strconv"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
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

	// The minigame's button routes. Custom ids must start with a slash for
	// disgo to route them, and the prefix must not start with inventory/:
	// that segment shape belongs to the /inventory pagination ids, and
	// patterns match a prefix.
	upgradeCardStartId   = "/upgrade-card/{card_id}/start"
	upgradeCardConfirmId = "/upgrade-card/{card_id}/confirm/{ev}"
	upgradeSessionPushId = "/upgrade-session/{session_id}/push"
	upgradeSessionBankId = "/upgrade-session/{session_id}/bank"

	upgradeCardStartFormat   = "/upgrade-card/%s/start"
	upgradeCardConfirmFormat = "/upgrade-card/%s/confirm/%d"
	upgradeSessionPushFormat = "/upgrade-session/%s/push"
	upgradeSessionBankFormat = "/upgrade-session/%s/bank"
)

// StartButtonID is the custom id of the Upgrade button /info shows on a card
// its viewer owns: pressing it opens the minigame's entry screen.
func StartButtonID(cardID uuid.UUID) string {
	return fmt.Sprintf(upgradeCardStartFormat, cardID)
}

type upgradeCommand struct {
	deps   *deps.Deps
	engine *upgrade.Engine
}

// UpgradeCommand builds the /upgrade command. The constructor runs once per
// process (building the command list is what registers job workers, see
// RegisterRoutes), so the engine's auto-bank worker registers exactly once.
func UpgradeCommand(deps *deps.Deps) builder.Command {
	var cmd upgradeCommand

	cmd.deps = deps
	cmd.engine = upgrade.NewEngine(deps)
	upgrade.RegisterWorkers(cmd.engine)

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
			r.ButtonComponent(upgradeCardStartId, cmd.HandleCardButton)
			r.ButtonComponent(upgradeCardConfirmId, cmd.HandleStartButton)
			r.ButtonComponent(upgradeSessionPushId, cmd.HandlePushButton)
			r.ButtonComponent(upgradeSessionBankId, cmd.HandleBankButton)
		},
	}
}

// HandleCommand shows the entry screen for the card the player named.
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

	return event.CreateMessage(StartView(card))
}

// HandleCardButton opens the entry screen for the card the button names:
// the Upgrade button /info puts on a card its viewer owns.
func (cmd *upgradeCommand) HandleCardButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	card, err := cmd.cardFromButton(event)
	if err != nil {
		return err
	}

	if ok, err := ui.OwnsMenu(event, card.PlayerID); !ok {
		return err
	}

	return event.CreateMessage(StartView(card).WithEphemeral(true))
}

// HandleStartButton takes the entry fee and opens the session.
func (cmd *upgradeCommand) HandleStartButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("Sorry, this upgrade is no longer valid..."))
	}

	// The button carries the EV its price was computed at.
	ev, err := strconv.Atoi(event.Vars["ev"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("Sorry, this upgrade is no longer valid..."))
	}

	session, err := cmd.engine.StartAt(event.Ctx, event.User().ID.String(), cardID, ev)
	if err != nil {
		return refuseUpgrade(event, err)
	}

	card, err := cmd.deps.DB.Cards.Find(event.Ctx, cardID)
	if err != nil {
		return err
	}

	return event.UpdateMessage(SessionView(card, session))
}

// HandlePushButton rolls one push on the session the button names.
func (cmd *upgradeCommand) HandlePushButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	sessionID, err := cmd.sessionFromButton(event)
	if err != nil {
		return err
	}

	out, err := cmd.engine.Push(event.Ctx, event.User().ID.String(), sessionID)
	if err != nil {
		return refuseUpgrade(event, err)
	}

	return cmd.replyOutcome(event, out)
}

// HandleBankButton banks the session's unbanked pile onto its card.
func (cmd *upgradeCommand) HandleBankButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	sessionID, err := cmd.sessionFromButton(event)
	if err != nil {
		return err
	}

	out, err := cmd.engine.Bank(event.Ctx, event.User().ID.String(), sessionID)
	if err != nil {
		return refuseUpgrade(event, err)
	}

	return event.UpdateMessage(EndView(out.Card, out))
}

// cardFromButton loads the card a button's custom id names.
func (cmd *upgradeCommand) cardFromButton(event *handler.ComponentEvent) (*models.Card, error) {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return nil, event.CreateMessage(ui.Ephemeral("Sorry, this upgrade is no longer valid..."))
	}

	card, err := cmd.deps.DB.Cards.Find(event.Ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, event.CreateMessage(ui.Ephemeral("Sorry, this card is gone..."))
		}
		return nil, err
	}
	return card, nil
}

// sessionFromButton parses the session id a button's custom id carries.
func (cmd *upgradeCommand) sessionFromButton(event *handler.ComponentEvent) (uuid.UUID, error) {
	sessionID, err := uuid.Parse(event.Vars["session_id"])
	if err != nil {
		return uuid.Nil(), event.CreateMessage(ui.Ephemeral("Sorry, this upgrade is no longer valid..."))
	}
	return sessionID, nil
}

// replyOutcome refreshes the session message with what the interaction did:
// the session view while it goes on, the end view once it is over or the
// card can no longer be shown.
func (cmd *upgradeCommand) replyOutcome(event *handler.ComponentEvent, out *upgrade.Outcome) error {
	if out.Expired || out.Step == upgrade.StepMiss || out.Step == upgrade.StepCapped || out.Card == nil {
		return event.UpdateMessage(EndView(out.Card, out))
	}
	return event.UpdateMessage(SessionView(out.Card, out.Session))
}

// refuseUpgrade answers a refused interaction with what went wrong, and
// passes real failures on to the generic error handler.
func refuseUpgrade(event *handler.ComponentEvent, err error) error {
	if msg := refusalFor(err); msg != "" {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	return err
}

// refusalFor maps an engine error to what to tell the player, empty when the
// error should bubble to the generic handler.
func refusalFor(err error) string {
	switch {
	case errors.Is(err, upgrade.ErrNotEnoughLiens):
		return "You don't have enough liens..."
	case errors.Is(err, upgrade.ErrPriceChanged):
		return "This card's EV changed since this screen was shown, so its price did too. Use `/upgrade` again."
	case errors.Is(err, upgrade.ErrCardMaxed):
		return "This card's EV is maxed."
	case errors.Is(err, upgrade.ErrCardUnavailable):
		return "This card is listed, on a mission or in an open trade."
	case errors.Is(err, upgrade.ErrSessionOpen):
		return "Finish your current upgrade first."
	case errors.Is(err, upgrade.ErrWrongPlayer):
		return "This isn't your upgrade."
	case errors.Is(err, upgrade.ErrSessionClosed):
		return "This upgrade is over."
	}
	return ""
}
