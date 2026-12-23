package listings

import (
	"errors"

	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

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

	err = l.market.Unlist(event.Ctx, listing)
	if errors.Is(err, market.ErrListingGone) {
		return event.CreateMessage(ui.Ephemeral("Too late: this listing was just bought or removed."))
	}
	if err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral(
		"You took **" + listing.Card.FullString() + "** off the market, it is back in your inventory."))
}
