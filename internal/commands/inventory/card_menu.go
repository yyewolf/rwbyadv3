package inventory

import (
	"fmt"
	"strings"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The /info card menu's routes. Each command owning an action registers its
// own item, the way the Upgrade and Buff buttons route to their commands.
const (
	cardMenuSelectId     = "/card-menu/{card_id}/select"
	cardMenuFavoriteId   = "/card-menu/{card_id}/favorite"
	cardMenuUnfavoriteId = "/card-menu/{card_id}/unfavorite"
	cardMenuReleaseId    = "/card-menu/{card_id}/release"
)

// cardMenuID fills a card menu route with the card it acts on.
func cardMenuID(route string, cardID uuid.UUID) string {
	return strings.Replace(route, "{card_id}", cardID.String(), 1)
}

// CardMenu is the overflow menu /info shows its card's owner beside the
// Upgrade and Buff buttons: the card actions that otherwise need a command
// and the card's number. Items the card cannot take right now stay in the
// menu, disabled, saying why, so the menu reads the same on every card.
func CardMenu(card *models.Card, selected, favorited bool) discord.OverflowMenuComponent {
	pick := discord.NewDefaultMenuActionItem("Select", cardMenuID(cardMenuSelectId, card.ID)).
		WithDescription("Fight with this card")
	if selected {
		pick = pick.WithDescription("Already your selected card").WithDisabled(true)
	}

	favorite := discord.NewDefaultMenuActionItem("Add to favorites", cardMenuID(cardMenuFavoriteId, card.ID)).
		WithDescription("Keeps it safe from release")
	if favorited {
		favorite = discord.NewDefaultMenuActionItem("Remove from favorites", cardMenuID(cardMenuUnfavoriteId, card.ID))
	}

	release := discord.NewDangerMenuActionItem("Release", cardMenuID(cardMenuReleaseId, card.ID)).
		WithDescription(fmt.Sprintf("Earn %dⱠ, irreversible", Payout(card)))
	switch {
	case selected:
		release = release.WithDescription("Select another card first").WithDisabled(true)
	case favorited:
		release = release.WithDescription("Remove it from your favorites first").WithDisabled(true)
	}

	// The release sits in a group of its own, apart from the harmless
	// actions above it.
	return discord.NewOverflowMenu(
		discord.NewOverflowMenuGroup(pick, favorite),
		discord.NewOverflowMenuGroup(release),
	)
}

// menuCard resolves the card a card menu item acts on. A nil card with a nil
// error means the clicker was told why nothing happens: the /info message is
// public, so anyone can open its menu, but only the owner may act on it.
func menuCard(event *handler.ComponentEvent, db *models.DB) (*models.Card, error) {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return nil, event.CreateMessage(ui.Ephemeral("This menu no longer works."))
	}

	card, err := db.Cards.Find(event.Ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, event.CreateMessage(ui.Ephemeral("This card is gone."))
		}
		return nil, err
	}

	if ok, err := ui.OwnsMenu(event, card.PlayerID); !ok {
		return nil, err
	}

	// Listed, auctioned and traded cards are out of the inventory, as the
	// commands taking a card number see it.
	if !card.Available {
		return nil, event.CreateMessage(ui.Ephemeral("This card is on the market or in a trade right now."))
	}

	return card, nil
}
