package listings

import (
	"errors"

	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (l *Listings) Add(event *handler.CommandEvent) error {
	currentPlayer, err := l.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	data := event.SlashCommandInteractionData()

	card, err := cardref.Find(event.Ctx, l.deps.DB, currentPlayer.ID, data.String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	listing := &models.Listing{PlayerID: currentPlayer.ID, CardID: card.ID, Price: int64(data.Int("price"))}

	err = l.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if err := tx.Listings.Insert(event.Ctx, listing); err != nil {
			return err
		}

		// The listing is recorded in the same transaction: the price, the
		// card and its rarity are in the data, so the market's history
		// needs no listings lookup.
		if err := ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:     ledger.KindListingCreated,
			Source:   ledger.SourceMarket,
			PlayerID: currentPlayer.ID,
			RefID:    listing.ID.String(),
			Data: map[string]any{
				"price":  listing.Price,
				"type":   card.CardType,
				"rarity": card.Rarity,
			},
		}); err != nil {
			return err
		}

		if currentPlayer.IsSelected(card.ID) {
			err := tx.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, nil))
			if err != nil {
				return err
			}
		}

		card.Metadata.Location = "listings"

		// Still mine and available? A trade accepted since the card was
		// loaded would otherwise leave it listed by its old owner.
		return tx.ClaimCard(event.Ctx, card.ID, currentPlayer.ID,
			ant.Set(&models.Cards.Metadata, card.Metadata),
			ant.Set(&models.Cards.Available, false),
		)
	})
	if errors.Is(err, models.ErrCardUnavailable) {
		return event.CreateMessage(ui.Ephemeral("Sorry, you do not have this card available anymore..."))
	}
	if err != nil {
		return err
	}

	l.deps.Events.Send(events.NewListing, listing.ID)

	return event.CreateMessage(ui.Ephemeral(
		"**" + card.FullString() + "** is on the market. Take it back with " +
			l.deps.CommandMention("market listings remove") + "."))
}
