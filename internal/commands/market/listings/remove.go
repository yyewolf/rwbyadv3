package listings

import (
	"errors"

	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// errListingGone says the listing was bought, or removed, between the time
// it was picked and the time it was claimed.
var errListingGone = errors.New("listing gone")

func (l *Listings) Remove(event *handler.CommandEvent) error {
	p, err := l.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	want := event.SlashCommandInteractionData().Int("listing")

	listing, err := l.deps.DB.Listings.
		Where(ant.Eq(&models.Listings.PlayerID, p.ID)).
		OrderBy(&models.Listings.CreatedAt).
		Offset(want - 1).
		IncludeOne(&models.Listings.Card).
		First(event.Ctx)
	if models.IsNotFound(err) {
		return event.CreateMessage(ui.Ephemeral("Sorry, you do not have a listing with this number..."))
	}
	if err != nil {
		return err
	}

	err = l.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// Deleting the listing first claims it, as a purchase does: if a
		// buyer got there first, the card is theirs and stays theirs.
		n, err := tx.Listings.
			Where(ant.Eq(&models.Listings.ID, listing.ID), ant.Eq(&models.Listings.PlayerID, p.ID)).
			Delete(event.Ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return errListingGone
		}

		listing.Card.Metadata.Location = "inventory"

		return tx.UpdateCard(event.Ctx, listing.CardID,
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, listing.Card.Metadata),
		)
	})
	if errors.Is(err, errListingGone) {
		return event.CreateMessage(ui.Ephemeral("Too late: this listing was just bought or removed."))
	}
	if err != nil {
		return err
	}

	l.deps.Events.Send(events.RemoveListing, listing.ID)

	return event.CreateMessage(ui.Ephemeral(
		"You took **" + listing.Card.FullString() + "** off the market, it is back in your inventory."))
}
