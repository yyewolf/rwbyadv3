package api

import (
	"context"
	"errors"
	"math"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

var (
	auctionsPerPage = 5

	errAuctionOutbid = errors.New("auction was outbid meanwhile")
	errBidTooLow     = errors.New("bid was below the current price")
)

func (h *MarketApiHandler) fetchAuctionByID(ctx context.Context, auctionID uuid.UUID) (*models.Auction, error) {
	return h.auctionsQuery().Where(ant.Eq(&models.Auctions.ID, auctionID)).Single(ctx)
}

func (h *MarketApiHandler) GetAuctions(ctx context.Context, in *SearchInput) (*api.Output[[]*views.Auction], error) {
	page, err := h.auctionsQuery().
		Where(search(&models.Auctions.OwnedBy, &models.Auctions.Card, in.Query)).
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
	auctions, err := h.auctionsQuery().Limit(10).All(ctx)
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

// extensionWindow is how close to its end a bid pushes an auction back:
// ten minutes, halved with each extension, down to five seconds.
func extensionWindow(extensions int) time.Duration {
	if extensions >= 7 {
		return 5 * time.Second
	}
	return time.Duration(600/math.Pow(2, float64(extensions))) * time.Second
}

// minBid is the lowest bid an auction takes over its highest bid: 50 Ⱡ to
// open it, then 49 Ⱡ more than the highest.
func minBid(highest int64) int64 {
	if highest == 0 {
		return 50
	}
	return highest + 49
}

func (h *MarketApiHandler) BidOnAuction(ctx context.Context, in *BidOnAuctionInput) (*api.Output[bool], error) {
	session := session.GetSessionFromContext(ctx)
	bidder := session.Player
	req := in.Body

	auctionID, err := uuid.Parse(in.AuctionID)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid auction ID.")
	}

	auction, err := h.fetchAuctionByID(ctx, auctionID)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while fetching the auction.")
	}

	bidAmount := req.BidAmount

	if bidder.AvailableBalance() < bidAmount {
		return nil, api.ValidationError("You do not have enough liens to bid this amount.", nil)
	}

	if bidAmount < minBid(auction.GetPrice()) {
		return nil, api.ValidationError("You need to bid a bit more.", nil)
	}

	slots, err := h.availableSlots(ctx, bidder)
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while bidding.")
	}
	if slots <= 0 {
		return nil, api.ValidationError("You do not have enough slots in your backpack to purchase this card.", nil)
	}

	latestBid, _ := auction.GetLatestBid()

	bid := &models.AuctionBid{AuctionID: auction.ID, PlayerID: bidder.ID, Price: bidAmount}
	extended := false

	err = h.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// Lock the auction so two bids cannot both refund the same bidder.
		locked, err := tx.Auctions.Where(ant.Eq(&models.Auctions.ID, auction.ID)).ForUpdate().Single(ctx)
		if err != nil {
			return err
		}
		highest, err := tx.AuctionBids.
			Where(ant.Eq(&models.AuctionBids.AuctionID, auction.ID)).
			OrderByDesc(&models.AuctionBids.Price).
			First(ctx)
		switch {
		case models.IsNotFound(err):
			highest = nil
		case err != nil:
			return err
		}
		if (highest == nil) != (latestBid == nil) || (highest != nil && highest.ID != latestBid.ID) {
			return errAuctionOutbid
		}

		// Lock the bidder's row: two bids cannot spend the same liens, and
		// the checks below see the balance and slots as they are now.
		bidder, err := tx.Players.Where(ant.Eq(&models.Players.ID, bidder.ID)).ForUpdate().Single(ctx)
		if err != nil {
			return err
		}
		if bidder.AvailableBalance() < bidAmount {
			return errNotEnoughLiens
		}

		// The highest bid in the transaction sets the floor.
		var top int64
		if highest != nil {
			top = highest.Price
		}
		if bidAmount < minBid(top) {
			return errBidTooLow
		}

		cards, err := tx.Cards.Where(ant.Eq(&models.Cards.PlayerID, bidder.ID)).Count(ctx)
		if err != nil {
			return err
		}
		if bidder.MaxSlots(h.deps.Config.App.BackpackSize)-cards-bidder.BackpackReservedSlots <= 0 {
			return errNotEnoughSlots
		}

		// Give the previous bidder their liens and slot back. The refund is
		// an escrow move back out of the held bid, recorded under the
		// auction's ref.
		if latestBid != nil {
			if err := ledger.Escrow(ctx, tx, latestBid.PlayerID, -latestBid.Price, ledger.SourceAuction, ledger.WithRef(auction.ID.String())); err != nil {
				return err
			}
			if err := tx.UpdatePlayer(ctx, latestBid.PlayerID,
				ant.Dec(&models.Players.BackpackReservedSlots, 1),
			); err != nil {
				return err
			}
		}

		if err := tx.AuctionBids.Insert(ctx, bid); err != nil {
			return err
		}

		// The new bid moves liens into the held pile, again an escrow.
		if err := ledger.Escrow(ctx, tx, bidder.ID, bidAmount, ledger.SourceAuction, ledger.WithRef(auction.ID.String())); err != nil {
			return err
		}
		if err := tx.UpdatePlayer(ctx, bidder.ID,
			ant.Inc(&models.Players.BackpackReservedSlots, 1),
		); err != nil {
			return err
		}

		// A bid close to the end pushes the end back.
		window := extensionWindow(locked.TimeExtensions)
		if time.Now().After(locked.EndsAt.Add(-window)) {
			_, err = tx.Auctions.Where(ant.Eq(&models.Auctions.ID, auction.ID)).Update(ctx,
				ant.Inc(&models.Auctions.TimeExtensions, 1),
				ant.Set(&models.Auctions.EndsAt, locked.EndsAt.Add(window)),
			)
			if err != nil {
				return err
			}
			extended = true
		}

		return nil
	})
	switch {
	case errors.Is(err, errAuctionOutbid):
		return nil, api.Conflict("Someone else bid on this auction meanwhile, please try again.")
	case errors.Is(err, errBidTooLow):
		return nil, api.ValidationError("You need to bid a bit more.", nil)
	case errors.Is(err, errNotEnoughLiens):
		return nil, api.ValidationError("You do not have enough liens to bid this amount.", nil)
	case errors.Is(err, errNotEnoughSlots):
		return nil, api.ValidationError("You do not have enough slots in your backpack to purchase this card.", nil)
	}
	if err != nil {
		return nil, HandleErrorJson(err, "An error occurred while bidding.")
	}

	h.deps.Events.Send(events.BidAuction, bid.ID)
	if extended {
		h.deps.Events.Send(events.UpdateAuction, auction.ID)
	}

	cardDescription := auction.Card.FullString()

	notifications.DispatchDm(h.deps, bidder, notifications.DmCategoryMarket, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Auction Bid").
				WithColor(h.deps.Config.App.BotColor).
				WithDescriptionf("You have bid **%d** Liens on `%s`.", bidAmount, cardDescription).
				WithEmbedFooter(h.deps.Footer()),
		),
	)

	if latestBid != nil && latestBid.PlayerID != bidder.ID {
		notifications.DispatchDm(h.deps, latestBid.Player, notifications.DmCategoryMarket, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Auction Outbid").
					WithColor(h.deps.Config.App.BotColor).
					WithDescriptionf("You have been outbid on `%s` by **%d** Liens.", cardDescription, bidAmount).
					WithEmbedFooter(h.deps.Footer()),
			),
		)
	}

	return api.OK(true), nil
}
