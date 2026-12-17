package api

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

var (
	listingsPerPage = 5

	errListingGone    = errors.New("listing was sold or removed meanwhile")
	errNotEnoughLiens = errors.New("not enough liens")
	errNotEnoughSlots = errors.New("not enough slots in the backpack")
)

// SearchInput is a page of a market search.
type SearchInput struct {
	api.PageQuery
	Query string `query:"query" doc:"Seller or card name or category to look for"`
}

func (h *MarketApiHandler) GetListings(ctx context.Context, in *SearchInput) (*api.Output[[]*views.Listing], error) {
	page, err := h.listingsQuery().
		Where(search(&models.Listings.OwnedBy, &models.Listings.Card, in.Query)).
		Page(ctx, in.PageNumber(), listingsPerPage)
	if err != nil {
		return nil, HandleErrorJson(fmt.Errorf("could not fetch listings: %w", err), "An error occurred while fetching listings.")
	}

	return api.Paginated(views.ListingsAs(page.Items, views.Public), api.NewPagination(page.Number, page.Size, page.Total)), nil
}

func (h *MarketApiHandler) GetLatestListings(ctx context.Context, _ *struct{}) (*api.Output[[]*views.Listing], error) {
	listings, err := h.listingsQuery().Limit(10).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching latest listings.")
	}

	return api.OK(views.ListingsAs(listings, views.Public)), nil
}

type PurchaseListingInput struct {
	ListingID string `path:"listingId" format:"uuid"`
}

func (h *MarketApiHandler) PurchaseListing(ctx context.Context, in *PurchaseListingInput) (*api.Output[bool], error) {
	session := session.GetSessionFromContext(ctx)
	buyer := session.Player

	listingID, err := uuid.Parse(in.ListingID)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid listing ID.")
	}

	listing, err := h.listingsQuery().Where(ant.Eq(&models.Listings.ID, listingID)).Single(ctx)
	if models.IsNotFound(err) {
		return nil, api.NotFound("This listing is no longer available.")
	}
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching the listing.")
	}
	seller := listing.OwnedBy

	if buyer.AvailableBalance() < listing.Price {
		return nil, api.ValidationError("You do not have enough liens to purchase this card.", nil)
	}

	slots, err := h.availableSlots(ctx, buyer)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while purchasing the listing.")
	}
	if slots <= 0 {
		return nil, api.ValidationError("You do not have enough available slots to purchase this card.", nil)
	}

	sellerEarnings := sellerShare(listing.Price)

	err = h.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// Deleting the listing first claims it: a second buyer finds it gone.
		n, err := tx.Listings.Where(ant.Eq(&models.Listings.ID, listing.ID)).Delete(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return errListingGone
		}

		// Lock the buyer's row: two purchases cannot spend the same liens.
		buyer, err := tx.Players.Where(ant.Eq(&models.Players.ID, buyer.ID)).ForUpdate().Single(ctx)
		if err != nil {
			return err
		}
		if buyer.AvailableBalance() < listing.Price {
			return errNotEnoughLiens
		}

		cardCount, err := tx.Cards.Where(ant.Eq(&models.Cards.PlayerID, buyer.ID)).Count(ctx)
		if err != nil {
			return err
		}
		if buyer.MaxSlots(h.deps.Config.App.BackpackSize)-cardCount-buyer.BackpackReservedSlots <= 0 {
			return errNotEnoughSlots
		}

		// The sale goes through the ledger: the buyer pays the price, the
		// seller keeps it less the market's fee, and every side is recorded
		// under the listing's ref. The buyer's funds were checked above and
		// the transfer itself does not check them.
		if err := ledger.Transfer(ctx, tx, buyer.ID, seller.ID, listing.Price, ledger.SourceMarket, ledger.WithRef(listing.ID.String())); err != nil {
			return err
		}
		fee := listing.Price - sellerEarnings
		if fee != 0 {
			if err := ledger.Liens(ctx, tx, seller.ID, -fee, ledger.SourceMarket, ledger.WithRef(listing.ID.String())); err != nil {
				return err
			}
		}

		listing.Card.Metadata.Location = "inventory"

		if err := tx.UpdateCard(ctx, listing.CardID,
			ant.Set(&models.Cards.PlayerID, buyer.ID),
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, listing.Card.Metadata),
		); err != nil {
			return err
		}

		// The sale's own rows: the card's move to the buyer, and one
		// listing.sold per side naming the other, each carrying the price
		// and the market's fee. The deltas stay zero here: the money is in
		// the liens.change rows above.
		sold := map[string]any{
			"price":     listing.Price,
			"fee":       fee,
			"card_type": listing.Card.CardType,
			"rarity":    listing.Card.Rarity,
		}
		if err := ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindCardMoved,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer.ID,
				OtherPlayerID: seller.ID,
				CardID:        &listing.CardID,
				RefID:         listing.ID.String(),
				Data: map[string]any{
					"how":    "market",
					"from":   seller.ID,
					"type":   listing.Card.CardType,
					"rarity": listing.Card.Rarity,
				},
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      seller.ID,
				OtherPlayerID: buyer.ID,
				RefID:         listing.ID.String(),
				Data:          sold,
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer.ID,
				OtherPlayerID: seller.ID,
				RefID:         listing.ID.String(),
				Data:          sold,
			},
		); err != nil {
			return err
		}

		// The card is the buyer's: their collection check runs in a
		// savepoint of the purchase transaction, logged and never fatal.
		badges.Collect(ctx, tx, ledger.SourceMarket, buyer.ID, cards.Cards, time.Now())
		return nil
	})
	switch {
	case errors.Is(err, errListingGone):
		return nil, api.NotFound("This listing is no longer available.")
	case errors.Is(err, errNotEnoughLiens):
		return nil, api.ValidationError("You do not have enough liens to purchase this card.", nil)
	case errors.Is(err, errNotEnoughSlots):
		return nil, api.ValidationError("You do not have enough available slots to purchase this card.", nil)
	}
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while purchasing the listing.")
	}

	h.deps.Events.Send(events.RemoveListing, listing.ID)

	cardDescription := listing.Card.FullString()

	notifications.DispatchDm(h.deps, buyer, notifications.DmCategoryMarket, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Listing Purchase").
				WithColor(h.deps.Config.App.BotColor).
				WithDescriptionf("You have purchased `%s` for **%d** Liens.", cardDescription, listing.Price).
				WithEmbedFooter(h.deps.Footer()),
		),
	)
	notifications.DispatchDm(h.deps, seller, notifications.DmCategoryMarket, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Listing Purchase").
				WithColor(h.deps.Config.App.BotColor).
				WithDescriptionf("You have sold `%s` for **%d** Liens (tax: **%d** Liens).", cardDescription, sellerEarnings, listing.Price-sellerEarnings).
				WithEmbedFooter(h.deps.Footer()),
		),
	)

	return api.OK(true), nil
}

// sellerShare is what a sold listing pays its seller: the price less a
// 13.5 % tax, at least 1 Ⱡ.
func sellerShare(price int64) int64 {
	tax := int64(float64(price) * 0.135)
	return max(price-tax, 1)
}
