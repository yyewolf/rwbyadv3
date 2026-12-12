package api

import (
	"errors"
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/views"
)

var (
	listingsPerPage = 5

	errListingGone = errors.New("listing was sold or removed meanwhile")
)

func (h *MarketApiHandler) GetListings(c *echo.Context) error {
	page, err := h.listingsQuery().
		Where(search(&models.Listings.OwnedBy, &models.Listings.Card, c.QueryParam("query"))).
		Page(c.Request().Context(), api.PageNumber(c), listingsPerPage)
	if err != nil {
		return HandleErrorJson(c, fmt.Errorf("could not fetch listings: %w", err), "An error occurred while fetching listings.")
	}

	return api.SendPaginated(c, views.ListingsAs(page.Items, views.Public), api.NewPagination(page.Number, page.Size, page.Total))
}

func (h *MarketApiHandler) GetLatestListings(c *echo.Context) error {
	listings, err := h.listingsQuery().Limit(10).All(c.Request().Context())
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching latest listings.")
	}

	return api.SendOK(c, views.ListingsAs(listings, views.Public))
}

func (h *MarketApiHandler) PurchaseListing(c *echo.Context) error {
	ctx := c.Request().Context()
	session := utils.GetSessionFromContext(c)
	buyer := session.Player

	listingID, err := uuid.Parse(c.Param("listingId"))
	if err != nil {
		return HandleErrorJson(c, err, "Invalid listing ID.")
	}

	listing, err := h.listingsQuery().Where(ant.Eq(&models.Listings.ID, listingID)).Single(ctx)
	if models.IsNotFound(err) {
		return api.SendNotFound(c, "This listing is no longer available.")
	}
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching the listing.")
	}
	seller := listing.OwnedBy

	if buyer.AvailableBalance() < listing.Price {
		return api.SendValidationError(c, "You do not have enough liens to purchase this card.", nil)
	}

	slots, err := h.availableSlots(ctx, buyer)
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while purchasing the listing.")
	}
	if slots <= 0 {
		return api.SendValidationError(c, "You do not have enough available slots to purchase this card.", nil)
	}

	tax := int64(float64(listing.Price) * 0.135)
	sellerEarnings := max(listing.Price-tax, 1)

	err = h.app.Db().Tx(ctx, func(tx *models.DB) error {
		// Deleting the listing first claims it: a second buyer finds it gone.
		n, err := tx.Listings.Where(ant.Eq(&models.Listings.ID, listing.ID)).Delete(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return errListingGone
		}

		if err := tx.UpdatePlayer(ctx, seller.ID, ant.Inc(&models.Players.Liens, sellerEarnings)); err != nil {
			return err
		}

		if err := tx.UpdatePlayer(ctx, buyer.ID, ant.Dec(&models.Players.Liens, listing.Price)); err != nil {
			return err
		}

		listing.Card.Metadata.Location = "inventory"

		return tx.UpdateCard(ctx, listing.CardID,
			ant.Set(&models.Cards.PlayerID, buyer.ID),
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, listing.Card.Metadata),
		)
	})
	if errors.Is(err, errListingGone) {
		return api.SendNotFound(c, "This listing is no longer available.")
	}
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while purchasing the listing.")
	}

	utils.App.DispatchRemoveListing(h.app, listing.ID)

	cardDescription := listing.Card.FullString()

	notifications.DispatchDm(h.app, buyer, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Listing Purchase").
				WithColor(h.app.Config().App.BotColor).
				WithDescriptionf("You have purchased `%s` for **%d** Liens.", cardDescription, listing.Price).
				WithEmbedFooter(h.app.Footer()),
		),
	)
	notifications.DispatchDm(h.app, seller, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Listing Purchase").
				WithColor(h.app.Config().App.BotColor).
				WithDescriptionf("You have sold `%s` for **%d** Liens (tax: **%d** Liens).", cardDescription, sellerEarnings, tax).
				WithEmbedFooter(h.app.Footer()),
		),
	)

	return api.SendOK(c, true)
}
