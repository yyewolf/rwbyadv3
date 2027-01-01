package market

import (
	"context"
	"errors"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

const auctionsPerPage = 5

func (h *MarketApiHandler) fetchAuctionByID(ctx context.Context, auctionID uuid.UUID) (*models.Auction, error) {
	return h.market.Auctions().Where(ant.Eq(&models.Auctions.ID, auctionID)).Single(ctx)
}

// AuctionSearchInput is a page of an auction search.
type AuctionSearchInput struct {
	SearchInput
	MinPrice int64  `query:"min_price" minimum:"0" doc:"Least best bid in liens, 0 for no limit"`
	MaxPrice int64  `query:"max_price" minimum:"0" doc:"Most best bid in liens, 0 for no limit"`
	Sort     string `query:"sort" enum:"newest,ending_soon,price_low,price_high,bids" default:"newest" doc:"Order of the auctions"`
}

// bestBid is an auction's price, 0 before its first bid.
func bestBid() ant.Expr[int64] {
	return ant.Func[int64]("COALESCE", ant.MaxRelated(&models.Auctions.Bids, &models.AuctionBids.Price), int64(0))
}

// priceBetween matches the auctions whose best bid is within the limits; 0 is
// no limit.
func priceBetween(lowest, highest int64) ant.Cond {
	var conds []ant.Cond
	if lowest > 0 {
		conds = append(conds, bestBid().Gte(lowest))
	}
	if highest > 0 {
		conds = append(conds, bestBid().Lte(highest))
	}
	return ant.And(conds...)
}

// auctionOrder is the terms of a sort the input allows. Every one ends on the
// id: equal auctions in no fixed order could repeat on, or miss from, a page.
func auctionOrder(sort string) []ant.Sort {
	newest := ant.Col(&models.Auctions.CreatedAt).Desc()
	id := ant.Col(&models.Auctions.ID).Asc()

	switch sort {
	case "ending_soon":
		return []ant.Sort{ant.Col(&models.Auctions.EndsAt).Asc(), id}
	case "price_low":
		return []ant.Sort{bestBid().Asc(), newest, id}
	case "price_high":
		return []ant.Sort{bestBid().Desc(), newest, id}
	case "bids":
		return []ant.Sort{ant.CountRelated(&models.Auctions.Bids).Desc(), newest, id}
	}
	return []ant.Sort{newest, id}
}

func (h *MarketApiHandler) GetAuctions(ctx context.Context, in *AuctionSearchInput) (*api.Output[[]*views.Auction], error) {
	page, err := h.market.Auctions().
		Where(
			search(&models.Auctions.OwnedBy, &models.Auctions.Card, in.Query),
			priceBetween(in.MinPrice, in.MaxPrice),
		).
		Order(auctionOrder(in.Sort)...).
		Page(ctx, in.PageNumber(), auctionsPerPage)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching the auctions.")
	}

	return api.Paginated(views.AuctionsAs(page.Items, views.Public), api.NewPagination(page.Number, page.Size, page.Total)), nil
}

type AuctionInput struct {
	AuctionID string `path:"auctionId" format:"uuid"`
}

func (h *MarketApiHandler) GetAuction(ctx context.Context, in *AuctionInput) (*api.Output[*views.Auction], error) {
	auctionID, err := uuid.Parse(in.AuctionID)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid auction ID.")
	}

	auction, err := h.fetchAuctionByID(ctx, auctionID)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching the auction.")
	}

	return api.OK(views.AuctionAs(auction, views.Public)), nil
}

func (h *MarketApiHandler) GetLatestAuctions(ctx context.Context, _ *struct{}) (*api.Output[[]*views.Auction], error) {
	auctions, err := h.market.Auctions().Limit(10).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching latest auctions.")
	}

	return api.OK(views.AuctionsAs(auctions, views.Public)), nil
}

type BidOnAuctionRequest struct {
	BidAmount int64 `json:"bid_amount" minimum:"50" doc:"Liens to bid"`
}

type BidOnAuctionInput struct {
	AuctionInput
	Body BidOnAuctionRequest
}

func (h *MarketApiHandler) BidOnAuction(ctx context.Context, in *BidOnAuctionInput) (*api.Output[bool], error) {
	bidder := session.GetSessionFromContext(ctx).Player

	auctionID, err := uuid.Parse(in.AuctionID)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid auction ID.")
	}

	err = h.market.Bid(ctx, bidder, auctionID, in.Body.BidAmount)
	switch {
	case err == nil:
		return api.OK(true), nil
	case errors.Is(err, market.ErrAuctionGone):
		return nil, api.NotFound("This auction is over.")
	case errors.Is(err, market.ErrOutbid):
		return nil, api.Conflict("Someone else bid on this auction meanwhile, please try again.")
	case errors.Is(err, market.ErrOwnSale):
		return nil, api.ValidationError("You cannot bid on your own auction.", nil)
	case errors.Is(err, market.ErrBidTooLow):
		return nil, api.ValidationError("You need to bid a bit more.", nil)
	case errors.Is(err, market.ErrNotEnoughLiens):
		return nil, api.ValidationError("You do not have enough liens to bid this amount.", nil)
	case errors.Is(err, market.ErrNotEnoughSlots):
		return nil, api.ValidationError("You do not have enough slots in your backpack to purchase this card.", nil)
	}
	return nil, HandleErrorJson(err, "An error occurred while bidding.")
}
