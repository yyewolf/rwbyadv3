package market

import (
	"context"
	"fmt"
	"math"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/announce"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// extensionWindow is how close to its end a bid pushes an auction back:
// ten minutes, halved with each extension, down to five seconds.
func extensionWindow(extensions int) time.Duration {
	if extensions >= 7 {
		return 5 * time.Second
	}
	return time.Duration(600/math.Pow(2, float64(extensions))) * time.Second
}

// MinBid is the lowest bid an auction takes over its highest bid: 50 Ⱡ to
// open it, then 49 Ⱡ more than the highest.
func MinBid(highest int64) int64 {
	if highest == 0 {
		return 50
	}
	return highest + 49
}

// StartAuction puts a card up for auction for that long, and announces it in
// the server it started from: guildID is nil from a DM. Its seller cannot call
// it off, only an admin can (see CancelAuction).
func (s *Service) StartAuction(ctx context.Context, seller *models.Player, card *models.Card, runs time.Duration, guildID *string) (*models.Auction, error) {
	auction := &models.Auction{PlayerID: seller.ID, CardID: card.ID, EndsAt: time.Now().Add(runs), GuildID: guildID}

	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		if err := tx.Auctions.Insert(ctx, auction); err != nil {
			return err
		}
		if err := putUp(ctx, tx, seller, card, inAuctions); err != nil {
			return err
		}
		return s.scheduleEnd(ctx, auction)
	})
	if err != nil {
		return nil, err
	}

	s.deps.Events.Send(events.NewAuction, auction.ID)

	// A server without market announcements gets nothing, and a failed one
	// must not fail the auction.
	announce.Market(ctx, s.deps.Discord, s.deps.DB, auction.GuildID, discord.NewMessageCreate().WithContent(
		fmt.Sprintf("%s put %s up for auction, ends <t:%d:R>", mention(auction.PlayerID), cardName(card), auction.EndsAt.Unix()),
	))
	return auction, nil
}

// Bid places a bid: the liens and a backpack slot are held until someone bids
// more, who frees them, or the auction ends. A bid close to the end pushes
// the end back.
func (s *Service) Bid(ctx context.Context, bidder *models.Player, auctionID uuid.UUID, amount int64) error {
	auction, err := s.Auctions().Where(ant.Eq(&models.Auctions.ID, auctionID)).Single(ctx)
	if models.IsNotFound(err) {
		return ErrAuctionGone
	}
	if err != nil {
		return err
	}
	previous, _ := auction.GetLatestBid()

	bid := &models.AuctionBid{AuctionID: auction.ID, PlayerID: bidder.ID, Price: amount}
	extended := false

	err = s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// Lock the auction so two bids cannot both refund the same bidder,
		// and none slips in while it closes.
		locked, err := tx.Auctions.Where(ant.Eq(&models.Auctions.ID, auction.ID)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return ErrAuctionGone
		}
		if err != nil {
			return err
		}
		if !locked.EndsAt.After(time.Now()) {
			return ErrAuctionGone
		}
		if locked.PlayerID == bidder.ID {
			return ErrOwnSale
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
		if (highest == nil) != (previous == nil) || (highest != nil && highest.ID != previous.ID) {
			return ErrOutbid
		}

		if err := s.lockBuyer(ctx, tx, bidder.ID, amount); err != nil {
			return err
		}

		var top int64
		if highest != nil {
			top = highest.Price
		}
		if amount < MinBid(top) {
			return ErrBidTooLow
		}

		// The previous bidder gets their liens and slot back, then the new
		// bid takes its own: both are escrow moves under the auction's ref.
		if highest != nil {
			if err := hold(ctx, tx, auction, highest.PlayerID, -highest.Price); err != nil {
				return err
			}
		}
		if err := tx.AuctionBids.Insert(ctx, bid); err != nil {
			return err
		}
		if err := hold(ctx, tx, auction, bidder.ID, amount); err != nil {
			return err
		}

		window := extensionWindow(locked.TimeExtensions)
		if time.Now().After(locked.EndsAt.Add(-window)) {
			if _, err := tx.Auctions.Where(ant.Eq(&models.Auctions.ID, auction.ID)).Update(ctx,
				ant.Inc(&models.Auctions.TimeExtensions, 1),
				ant.Set(&models.Auctions.EndsAt, locked.EndsAt.Add(window)),
			); err != nil {
				return err
			}
			extended = true
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.deps.Events.Send(events.BidAuction, bid.ID)
	if extended {
		s.deps.Events.Send(events.UpdateAuction, auction.ID)
	}

	card := auction.Card.FullString()
	s.tell(bidder, "Auction Bid", "You have bid **%d** Liens on `%s`.", amount, card)
	if previous != nil && previous.PlayerID != bidder.ID {
		s.tell(previous.Player, "Auction Outbid", "You have been outbid on `%s` by **%d** Liens.", card, amount)
	}
	return nil
}

// CancelAuction calls a running auction off for an admin: the highest bidder
// gets their liens and slot back, the seller their card, and both are told.
// also runs in the same transaction, with the bid that was given back, nil
// without one.
func (s *Service) CancelAuction(ctx context.Context, auction *models.Auction, also func(tx *models.DB, refunded *models.AuctionBid) error) error {
	var refunded *models.AuctionBid
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// The same lock as a bid and the end: neither happens meanwhile.
		locked, err := tx.Auctions.Where(ant.Eq(&models.Auctions.ID, auction.ID)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return ErrAuctionGone
		}
		if err != nil {
			return err
		}
		// Past its end it is sold: the job is about to settle it.
		if !locked.EndsAt.After(time.Now()) {
			return ErrAuctionGone
		}

		// Only the highest bid holds anything: the others were freed when
		// they were outbid.
		refunded, err = tx.AuctionBids.
			Where(ant.Eq(&models.AuctionBids.AuctionID, auction.ID)).
			IncludeOne(&models.AuctionBids.Player).
			OrderByDesc(&models.AuctionBids.Price).
			First(ctx)
		switch {
		case models.IsNotFound(err):
			refunded = nil
		case err != nil:
			return err
		default:
			if err := hold(ctx, tx, locked, refunded.PlayerID, -refunded.Price); err != nil {
				return err
			}
		}

		if err := handOver(ctx, tx, auction.Card, auction.PlayerID); err != nil {
			return err
		}
		if err := also(tx, refunded); err != nil {
			return err
		}
		// Bids go with the auction (ON DELETE CASCADE)
		return tx.Auctions.DeleteByID(ctx, auction.ID)
	})
	if err != nil {
		return err
	}

	s.deps.Events.Send(events.RemoveAuction, auction.ID)

	card := auction.Card.FullString()
	s.tell(auction.OwnedBy, "Auction Cancelled", "An admin cancelled your auction of `%s`. The card is back in your inventory.", card)
	if refunded != nil {
		s.tell(refunded.Player, "Auction Cancelled", "An admin cancelled the auction of `%s`. Your bid of **%d** Liens is back in your wallet.", card, refunded.Price)
	}
	return nil
}

// hold moves a bid's liens into escrow with a slot of the backpack, or, for a
// negative price, gives both back.
func hold(ctx context.Context, tx *models.DB, auction *models.Auction, playerID string, price int64) error {
	if err := ledger.Escrow(ctx, tx, playerID, price, ledger.SourceAuction, ledger.WithRef(auction.ID.String())); err != nil {
		return err
	}
	slot := ant.Inc(&models.Players.BackpackReservedSlots, 1)
	if price < 0 {
		slot = ant.Dec(&models.Players.BackpackReservedSlots, 1)
	}
	return tx.UpdatePlayer(ctx, playerID, slot)
}

// cardName is the card's definition name, or its type id when the library
// does not know the definition.
func cardName(card *models.Card) string {
	if def := card.Primitive(); def != nil {
		return def.Name
	}
	return card.CardType
}

// mention renders a user mention: announcements show it, they never ping.
func mention(playerID string) string {
	return "<@" + playerID + ">"
}
