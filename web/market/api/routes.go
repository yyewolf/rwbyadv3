package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
)

type MarketApiHandler struct {
	app interfaces.App

	listeners utils.Listeners

	// mu guards the latest listings and auctions: market events arrive on
	// their own goroutines.
	mu             sync.Mutex
	latestListings []*models.Listing
	latestAuctions []*models.Auction
}

func HandleErrorJson(c *echo.Context, err error, userMessage string) error {
	logrus.WithError(err).Error(userMessage)
	return api.NewErrorResponse[any](api.ErrorInternalServerError, userMessage).JSON(c, http.StatusInternalServerError)
}

func RegisterAPIRoutes(app interfaces.App, g *echo.Group) {
	handler := &MarketApiHandler{app: app}

	app.Events().On(events.NewListing, handler.OnAddListing)
	app.Events().On(events.RemoveListing, handler.OnRemoveListing)

	app.Events().On(events.NewAuction, handler.OnAddAuction)
	app.Events().On(events.UpdateAuction, handler.OnUpdateAuction)
	app.Events().On(events.RemoveAuction, handler.OnRemoveAuction)
	app.Events().On(events.BidAuction, handler.OnNewBid)

	handler.ReloadListings()
	handler.ReloadAuctions()

	// SSE
	g.GET("/sse", handler.SSE)

	// Main page routes
	g.GET("/latest/listings", handler.GetLatestListings)
	g.GET("/latest/auctions", handler.GetLatestAuctions)

	// Listings routes
	g.GET("/listings", handler.GetListings)
	g.POST("/listings/:listingId", handler.PurchaseListing, auth.DiscordHandler.RequireAuth(discord.WithRedirect(discord.RedirectMarket)))

	// Auctions routes
	g.GET("/auctions", handler.GetAuctions)
	g.GET("/auctions/:auctionId", handler.GetAuction)
	g.POST("/auctions/:auctionId", handler.BidOnAuction, auth.DiscordHandler.RequireAuth(discord.WithRedirect(discord.RedirectMarket)))
}

// listingsQuery is listings with what the market shows of them.
func (h *MarketApiHandler) listingsQuery() *ant.Query[models.Listing] {
	return h.app.Db().Listings.
		IncludeOne(&models.Listings.OwnedBy).
		IncludeOne(&models.Listings.Card, models.WithCardDetails).
		OrderByDesc(&models.Listings.CreatedAt)
}

// auctionsQuery is running auctions with what the market shows of them,
// bids highest first.
func (h *MarketApiHandler) auctionsQuery() *ant.Query[models.Auction] {
	return h.app.Db().Auctions.
		Where(ant.Gte(&models.Auctions.EndsAt, time.Now())).
		IncludeOne(&models.Auctions.OwnedBy).
		IncludeOne(&models.Auctions.Card, models.WithCardDetails).
		Include(&models.Auctions.Bids, func(q *ant.Query[models.AuctionBid]) *ant.Query[models.AuctionBid] {
			return q.IncludeOne(&models.AuctionBids.Player).OrderByDesc(&models.AuctionBids.Price)
		}).
		OrderByDesc(&models.Auctions.CreatedAt)
}

// search matches a seller's name or a card's name or categories.
func search(owner **models.Player, card **models.Card, query string) ant.Cond {
	pattern := "%" + query + "%"
	return ant.Or(
		ant.HasOne(owner, ant.ILike(&models.Players.Username, pattern)),
		ant.HasOne(card, ant.HasOne(&models.Cards.Type, ant.Or(
			ant.ILike(&models.CardTypes.Name, pattern),
			ant.ILike(&models.CardTypes.SCategories, pattern),
		))),
	)
}

// availableSlots is how many more cards a player has room for.
func (h *MarketApiHandler) availableSlots(ctx context.Context, p *models.Player) (int64, error) {
	cards, err := h.app.Db().Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Count(ctx)
	if err != nil {
		return 0, err
	}
	return utils.Players.MaxSlots(p) - cards - p.BackpackReservedSlots, nil
}

func (h *MarketApiHandler) ReloadListings() {
	listings, err := h.listingsQuery().Limit(10).All(context.Background())
	if err != nil {
		logrus.WithError(err).Error("could not load the latest listings")
		return
	}

	h.mu.Lock()
	h.latestListings = listings
	h.mu.Unlock()
}

func (h *MarketApiHandler) ReloadAuctions() {
	auctions, err := h.auctionsQuery().Limit(10).All(context.Background())
	if err != nil {
		logrus.WithError(err).Error("could not load the latest auctions")
		return
	}

	h.mu.Lock()
	h.latestAuctions = auctions
	h.mu.Unlock()
}
