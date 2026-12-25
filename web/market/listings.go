package market

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

const listingsPerPage = 5

// SearchInput is a page of a market search.
type SearchInput struct {
	api.PageQuery
	Query string `query:"query" doc:"Seller or card name or category to look for"`
}

func (h *MarketApiHandler) GetListings(ctx context.Context, in *SearchInput) (*api.Output[[]*views.Listing], error) {
	page, err := h.market.Listings().
		Where(search(&models.Listings.OwnedBy, &models.Listings.Card, in.Query)).
		Page(ctx, in.PageNumber(), listingsPerPage)
	if err != nil {
		return nil, HandleErrorJson(fmt.Errorf("could not fetch listings: %w", err), "An error occurred while fetching listings.")
	}

	return api.Paginated(views.ListingsAs(page.Items, views.Public), api.NewPagination(page.Number, page.Size, page.Total)), nil
}

func (h *MarketApiHandler) GetLatestListings(ctx context.Context, _ *struct{}) (*api.Output[[]*views.Listing], error) {
	listings, err := h.market.Listings().Limit(10).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching latest listings.")
	}

	return api.OK(views.ListingsAs(listings, views.Public)), nil
}

type PurchaseListingInput struct {
	ListingID string `path:"listingId" format:"uuid"`
}

func (h *MarketApiHandler) PurchaseListing(ctx context.Context, in *PurchaseListingInput) (*api.Output[bool], error) {
	buyer := session.GetSessionFromContext(ctx).Player

	listingID, err := uuid.Parse(in.ListingID)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid listing ID.")
	}

	err = h.market.Buy(ctx, buyer, listingID)
	switch {
	case err == nil:
		return api.OK(true), nil
	case errors.Is(err, market.ErrListingGone):
		return nil, api.NotFound("This listing is no longer available.")
	case errors.Is(err, market.ErrOwnSale):
		return nil, api.ValidationError("You cannot buy your own listing. Remove it instead.", nil)
	case errors.Is(err, market.ErrNotEnoughLiens):
		return nil, api.ValidationError("You do not have enough liens to purchase this card.", nil)
	case errors.Is(err, market.ErrNotEnoughSlots):
		return nil, api.ValidationError("You do not have enough available slots to purchase this card.", nil)
	}
	return nil, HandleErrorJson(err, "An error occurred while purchasing the listing.")
}
