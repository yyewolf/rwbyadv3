// Package market is where players sell each other cards: listings at a fixed
// price, and auctions to the highest bidder. Discord puts cards up for sale
// and the website buys them; both do it here, so the rules, the ledger rows
// and the messages are the same whichever way a sale goes.
package market

import (
	"context"
	"errors"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

var (
	// ErrListingGone says the listing was sold or removed meanwhile.
	ErrListingGone = errors.New("market: the listing is gone")
	// ErrAuctionGone says the auction ended.
	ErrAuctionGone = errors.New("market: the auction is over")
	// ErrOutbid says someone else bid while this bid was being placed.
	ErrOutbid = errors.New("market: outbid meanwhile")
	// ErrBidTooLow refuses a bid under MinBid.
	ErrBidTooLow = errors.New("market: the bid is too low")
	// ErrNotEnoughLiens and ErrNotEnoughSlots refuse a buyer.
	ErrNotEnoughLiens = errors.New("market: not enough liens")
	ErrNotEnoughSlots = errors.New("market: not enough slots in the backpack")
	// ErrOwnSale refuses a seller bidding on their own auction or buying
	// their own listing: it would undo a sale that cannot be called off, or
	// push a real bidder's price up.
	ErrOwnSale = errors.New("market: you cannot buy your own card")
)

// Where a card's metadata says it is.
const (
	inInventory = "inventory"
	inListings  = "listings"
	inAuctions  = "auctions"
)

// Deps is what the market reads: the database, the job client its auction
// ends and DMs go through, the bus the live market pages listen on, the
// backpack size and embed color from the config, and Discord for the
// seller's end of auction DM and the server announcements. Discord and
// Footer may be nil (tests): the DM and the announcements are skipped and
// the embeds go without a footer.
type Deps struct {
	DB      *models.DB
	Jobs    *jobs.Client
	Events  *events.Bus
	Config  *env.Config
	Discord notifications.Messenger
	Footer  func() *discord.EmbedFooter
}

// Service runs the market. It holds no state of its own.
type Service struct {
	deps Deps
}

func New(d Deps) *Service {
	return &Service{deps: d}
}

// footer is the embeds' footer, none without a Footer.
func (s *Service) footer() *discord.EmbedFooter {
	if s.deps.Footer == nil {
		return nil
	}
	return s.deps.Footer()
}

// Listings is the listings with what the market shows of them, newest first.
func (s *Service) Listings() *ant.Query[models.Listing] {
	return s.deps.DB.Listings.
		IncludeOne(&models.Listings.OwnedBy).
		IncludeOne(&models.Listings.Card, models.WithCardDetails).
		OrderByDesc(&models.Listings.CreatedAt)
}

// Auctions is the running auctions with what the market shows of them, newest
// first, their bids highest first.
func (s *Service) Auctions() *ant.Query[models.Auction] {
	return s.deps.DB.Auctions.
		Where(ant.Gte(&models.Auctions.EndsAt, time.Now())).
		IncludeOne(&models.Auctions.OwnedBy).
		IncludeOne(&models.Auctions.Card, models.WithCardDetails).
		Include(&models.Auctions.Bids, func(q *ant.Query[models.AuctionBid]) *ant.Query[models.AuctionBid] {
			return q.IncludeOne(&models.AuctionBids.Player).OrderByDesc(&models.AuctionBids.Price)
		}).
		OrderByDesc(&models.Auctions.CreatedAt)
}

// lockBuyer locks the player's row, so two purchases cannot spend the same
// liens or fill the same slot, and checks they can pay price and hold one
// more card.
func (s *Service) lockBuyer(ctx context.Context, tx *models.DB, playerID string, price int64) error {
	buyer, err := tx.Players.Where(ant.Eq(&models.Players.ID, playerID)).ForUpdate().Single(ctx)
	if err != nil {
		return err
	}
	if buyer.AvailableBalance() < price {
		return ErrNotEnoughLiens
	}

	cards, err := tx.Cards.Where(ant.Eq(&models.Cards.PlayerID, buyer.ID)).Count(ctx)
	if err != nil {
		return err
	}
	if buyer.FreeSlots(s.deps.Config.App.BackpackSize, cards) <= 0 {
		return ErrNotEnoughSlots
	}
	return nil
}

// putUp takes a card out of its owner's inventory to sell it, and unselects
// it. It is models.ErrCardUnavailable when the card is not theirs to sell: a
// trade accepted since it was loaded would otherwise leave it on the market
// by its old owner.
func putUp(ctx context.Context, tx *models.DB, owner *models.Player, card *models.Card, location string) error {
	if owner.IsSelected(card.ID) {
		if err := tx.UpdatePlayer(ctx, owner.ID, ant.Set(&models.Players.SelectedCardID, nil)); err != nil {
			return err
		}
	}

	card.Metadata.Location = location

	return tx.ClaimCard(ctx, card.ID, owner.ID,
		ant.Set(&models.Cards.Metadata, card.Metadata),
		ant.Set(&models.Cards.Available, false),
	)
}

// handOver puts a card that was for sale in a player's inventory.
func handOver(ctx context.Context, tx *models.DB, card *models.Card, playerID string) error {
	card.Metadata.Location = inInventory

	return tx.UpdateCard(ctx, card.ID,
		ant.Set(&models.Cards.PlayerID, playerID),
		ant.Set(&models.Cards.Available, true),
		ant.Set(&models.Cards.Metadata, card.Metadata),
	)
}

// tell queues a market DM.
func (s *Service) tell(p *models.Player, title, format string, args ...any) {
	notifications.DispatchDm(s.deps.Jobs, p, notifications.DmCategoryMarket, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle(title).
				WithColor(s.deps.Config.App.BotColor).
				WithDescriptionf(format, args...).
				WithEmbedFooter(s.footer()),
		),
	)
}
