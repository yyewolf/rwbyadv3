package api

import (
	"context"
	"errors"
	"math"
	"time"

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
	auctionsPerPage = 5

	errAuctionOutbid = errors.New("auction was outbid meanwhile")
)

func (h *MarketApiHandler) fetchAuctionByID(ctx context.Context, auctionID uuid.UUID) (*models.Auction, error) {
	return h.auctionsQuery().Where(ant.Eq(&models.Auctions.ID, auctionID)).Single(ctx)
}

func (h *MarketApiHandler) GetAuctions(c *echo.Context) error {
	page, err := h.auctionsQuery().
		Where(search(&models.Auctions.OwnedBy, &models.Auctions.Card, c.QueryParam("query"))).
		Page(c.Request().Context(), api.PageNumber(c), auctionsPerPage)
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching the auctions.")
	}

	return api.SendPaginated(c, views.AuctionsAs(page.Items, views.Public), api.NewPagination(page.Number, page.Size, page.Total))
}

func (h *MarketApiHandler) GetAuction(c *echo.Context) error {
	auctionID, err := uuid.Parse(c.Param("auctionId"))
	if err != nil {
		return HandleErrorJson(c, err, "Invalid auction ID.")
	}

	auction, err := h.fetchAuctionByID(c.Request().Context(), auctionID)
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching the auction.")
	}

	return api.SendOK(c, views.AuctionAs(auction, views.Public))
}

func (h *MarketApiHandler) GetLatestAuctions(c *echo.Context) error {
	auctions, err := h.auctionsQuery().Limit(10).All(c.Request().Context())
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching latest auctions.")
	}

	return api.SendOK(c, views.AuctionsAs(auctions, views.Public))
}

type BidOnAuctionRequest struct {
	BidAmount int64 `json:"bid_amount" validate:"required,min=50"`
}

// extensionWindow is how close to its end a bid pushes an auction back:
// ten minutes, halved with each extension, down to five seconds.
func extensionWindow(extensions int) time.Duration {
	if extensions >= 7 {
		return 5 * time.Second
	}
	return time.Duration(600/math.Pow(2, float64(extensions))) * time.Second
}

func (h *MarketApiHandler) BidOnAuction(c *echo.Context) error {
	ctx := c.Request().Context()
	session := utils.GetSessionFromContext(c)
	bidder := session.Player

	var req BidOnAuctionRequest
	if err := c.Bind(&req); err != nil {
		return HandleErrorJson(c, err, "Invalid request data.")
	}

	auctionID, err := uuid.Parse(c.Param("auctionId"))
	if err != nil {
		return HandleErrorJson(c, err, "Invalid auction ID.")
	}

	auction, err := h.fetchAuctionByID(ctx, auctionID)
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while fetching the auction.")
	}

	bidAmount := req.BidAmount

	if bidder.AvailableBalance() < bidAmount {
		return api.SendValidationError(c, "You do not have enough liens to bid this amount.", nil)
	}

	if bidAmount < auction.GetPrice()+49 {
		return api.SendValidationError(c, "You need to bid a bit more.", nil)
	}

	slots, err := h.availableSlots(ctx, bidder)
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while bidding.")
	}
	if slots <= 0 {
		return api.SendValidationError(c, "You do not have enough slots in your backpack to purchase this card.", nil)
	}

	latestBid, _ := auction.GetLatestBid()

	bid := &models.AuctionBid{AuctionID: auction.ID, PlayerID: bidder.ID, Price: bidAmount}
	extended := false

	err = h.app.Db().Tx(ctx, func(tx *models.DB) error {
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

		// Give the previous bidder their liens and slot back.
		if latestBid != nil {
			err = tx.UpdatePlayer(ctx, latestBid.PlayerID,
				ant.Inc(&models.Players.Liens, latestBid.Price),
				ant.Dec(&models.Players.LiensInAuction, latestBid.Price),
				ant.Dec(&models.Players.BackpackReservedSlots, 1),
			)
			if err != nil {
				return err
			}
		}

		if err := tx.AuctionBids.Insert(ctx, bid); err != nil {
			return err
		}

		err = tx.UpdatePlayer(ctx, bidder.ID,
			ant.Inc(&models.Players.LiensInAuction, bidAmount),
			ant.Dec(&models.Players.Liens, bidAmount),
			ant.Inc(&models.Players.BackpackReservedSlots, 1),
		)
		if err != nil {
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
	if errors.Is(err, errAuctionOutbid) {
		return api.SendConflict(c, "Someone else bid on this auction meanwhile, please try again.")
	}
	if err != nil {
		return HandleErrorJson(c, err, "An error occurred while bidding.")
	}

	utils.App.DispatchNewBid(h.app, bid.ID)
	if extended {
		utils.App.DispatchUpdateAuction(h.app, auction.ID)
	}

	cardDescription := auction.Card.FullString()

	notifications.DispatchDm(h.app, bidder, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Auction Bid").
				WithColor(h.app.Config().App.BotColor).
				WithDescriptionf("You have bid **%d** Liens on `%s`.", bidAmount, cardDescription).
				WithEmbedFooter(h.app.Footer()),
		),
	)

	if latestBid != nil && latestBid.PlayerID != bidder.ID {
		notifications.DispatchDm(h.app, latestBid.Player, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Auction Outbid").
					WithColor(h.app.Config().App.BotColor).
					WithDescriptionf("You have been outbid on `%s` by **%d** Liens.", cardDescription, bidAmount).
					WithEmbedFooter(h.app.Footer()),
			),
		)
	}

	return api.SendOK(c, true)
}
