package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui/confirmation"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	removeName        = "remove"
	removeDescription = "Release a card from your inventory for liens"

	// The prefix must not start with inventory/: that segment shape belongs
	// to the /inventory pagination ids, and patterns match a prefix.
	removeConfirmationId     = "remove-card/{card_id}/confirmation"
	removeConfirmationFormat = "remove-card/%s/confirmation"
)

// errCardGone says the card vanished while the player was confirming.
var errCardGone = errors.New("card is gone")

type removeCommand struct {
	deps *deps.Deps

	confirmation *confirmation.Handler
}

func RemoveCommand(deps *deps.Deps) builder.Command {
	var cmd removeCommand

	cmd.deps = deps
	cmd.confirmation = confirmation.NewHandler(deps, removeConfirmationId, cmd.removeAfterValidation)

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        removeName,
			Description: removeDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to remove ? A number, or latest.",
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			cmd.confirmation.SetupMux(r)
			r.MenuActionItemComponent(cardMenuReleaseId, cmd.HandleMenu)
		},
	}
}

// Payout is how many liens releasing a card pays: more level, more rarity.
func Payout(card *models.Card) int64 {
	return 50 + 10*card.Level + 25*int64(card.Rarity)
}

func (cmd *removeCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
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

	return cmd.ask(event.Ctx, event, currentPlayer, card)
}

// HandleMenu asks to release the card from the /info card menu. The menu
// already disables the item on a card that cannot go, but it may be stale.
func (cmd *removeCommand) HandleMenu(_ discord.MenuActionItemInteractionData, event *handler.ComponentEvent) error {
	card, err := menuCard(event, cmd.deps.DB)
	if card == nil || err != nil {
		return err
	}

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}

	return cmd.ask(event.Ctx, event, currentPlayer, card)
}

// ask shows the release confirmation for the card, or why it cannot go.
func (cmd *removeCommand) ask(ctx context.Context, event ui.Replier, currentPlayer *models.Player, card *models.Card) error {
	refusal, err := cmd.removableRefusal(ctx, currentPlayer, card.ID)
	if err != nil {
		return err
	}
	if refusal != "" {
		return event.CreateMessage(ui.Ephemeral(refusal))
	}

	return cmd.confirmation.AskForConfirmation(
		event,
		strings.Join([]string{
			fmt.Sprintf("Card : `%s`", card.FullString()),
			fmt.Sprintf("You will earn **%d**Ⱡ.", Payout(card)),
			"Are you sure that you want to remove this card ? This is **irreversible**.",
		}, "\n"),
		fmt.Sprintf(removeConfirmationFormat, card.ID),
	)
}

// removableRefusal returns why a card cannot be removed, or "" when it can.
func (cmd *removeCommand) removableRefusal(ctx context.Context, currentPlayer *models.Player, cardID uuid.UUID) (string, error) {
	if currentPlayer.IsSelected(cardID) {
		return "You cannot remove your selected card, select another one first.", nil
	}

	favorited, err := cmd.deps.DB.IsCardFavorite(ctx, currentPlayer.ID, cardID)
	if err != nil {
		return "", err
	}
	if favorited {
		return "This card is in your favorites, remove it from there first (`/favorite remove`).", nil
	}

	return "", nil
}

func (cmd *removeCommand) removeAfterValidation(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}

	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Sorry, this confirmation is no longer valid...").
			WithEphemeral(true),
		)
	}

	card, err := cmd.deps.DB.Cards.
		Where(
			ant.Eq(&models.Cards.ID, cardID),
			ant.Eq(&models.Cards.PlayerID, currentPlayer.ID),
			ant.Eq(&models.Cards.Available, true),
		).
		Single(event.Ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have this card available anymore...").
				WithEphemeral(true),
			)
		}
		return err
	}

	refusal, err := cmd.removableRefusal(event.Ctx, currentPlayer, cardID)
	if err != nil {
		return err
	}
	if refusal != "" {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent(refusal).
			WithEphemeral(true),
		)
	}

	payout := Payout(card)

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		deleted, err := tx.Cards.
			Where(
				ant.Eq(&models.Cards.ID, cardID),
				ant.Eq(&models.Cards.PlayerID, currentPlayer.ID),
				// Listed, auctioned or traded since the confirmation was shown.
				ant.Eq(&models.Cards.Available, true),
			).
			Delete(event.Ctx)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return errCardGone
		}

		// The release is recorded in the same transaction, with the type,
		// rarity and payout in the data; the payout's money is the
		// liens.change row below.
		if err := ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:     ledger.KindCardReleased,
			Source:   ledger.SourceRelease,
			PlayerID: currentPlayer.ID,
			CardID:   &cardID,
			RefID:    cardID.String(),
			Data: map[string]any{
				"type":   card.CardType,
				"rarity": card.Rarity,
				"payout": payout,
			},
		}); err != nil {
			return err
		}

		return ledger.Liens(event.Ctx, tx, currentPlayer.ID, payout, ledger.SourceRelease, ledger.WithRef(cardID.String()))
	})
	switch {
	case errors.Is(err, errCardGone):
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Sorry, you do not have this card available anymore...").
			WithEphemeral(true),
		)
	case err != nil:
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithContent(strings.Join([]string{
				fmt.Sprintf("You removed :\n`%s`", card.FullString()),
				fmt.Sprintf("You earned **%d**Ⱡ.", payout),
			}, "\n")).
			WithEphemeral(true),
	)
}
