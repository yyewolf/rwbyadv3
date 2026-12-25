package market

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/announce"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// AuctionEndArgs closes an auction. The job is scheduled for the end time;
// a bid that extends the auction makes the job snooze until the new end.
type AuctionEndArgs struct {
	AuctionID uuid.UUID `json:"auction_id"`
}

func (AuctionEndArgs) Kind() string { return "auction_end" }

// errAuctionExtended says a late bid pushed the end back while the worker
// was closing the auction: the job waits for the new end time.
var errAuctionExtended = errors.New("auction end moved back")

type auctionEndWorker struct {
	river.WorkerDefaults[AuctionEndArgs]
	market *Service
}

func (w *auctionEndWorker) Work(ctx context.Context, job *river.Job[AuctionEndArgs]) error {
	return w.market.endAuction(ctx, job.Args.AuctionID)
}

// RegisterWorkers adds the worker that ends the auctions, and queues an end
// for every open one: a database kept from before the bot ran its own job
// queue has auctions without one, and unique inserts skip the others. Call
// once, before the job client starts.
func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &auctionEndWorker{market: s})
	s.scheduleOpenEnds(context.Background())
}

func (s *Service) scheduleOpenEnds(ctx context.Context) {
	auctions, err := s.deps.DB.Auctions.All(ctx)
	if err != nil {
		slog.Error("could not list the open auctions to schedule their ends", "err", err)
		return
	}

	for _, auction := range auctions {
		if err := s.scheduleEnd(ctx, auction); err != nil {
			slog.Error("could not schedule the end of an auction", "err", err, "auction_id", auction.ID)
		}
	}
}

// scheduleEnd queues the end of an auction; inserting it twice is a no-op.
func (s *Service) scheduleEnd(ctx context.Context, auction *models.Auction) error {
	_, err := s.deps.Jobs.Insert(ctx, AuctionEndArgs{AuctionID: auction.ID}, jobs.UniqueAt(auction.EndsAt))
	return err
}

// endAuction settles an auction whose time has come: the card goes to the
// highest bidder and their liens to the seller, or back to the seller when
// nobody bid.
func (s *Service) endAuction(ctx context.Context, id uuid.UUID) error {
	// Advisory read, only to wait for the right time without opening a
	// transaction. The transaction below re-reads everything it settles.
	auction, err := s.deps.DB.Auctions.
		Where(ant.Eq(&models.Auctions.ID, id)).
		Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}

	// A late bid pushed the end back: wait for the new end time
	if auction.EndsAt.After(time.Now()) {
		return river.JobSnooze(time.Until(auction.EndsAt))
	}

	logger := slog.Default().
		With("job", "auction_end").
		With("user_id", auction.PlayerID).
		With("auction_id", auction.ID)

	var (
		message      string
		announceText string
	)

	err = s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// Lock the auction so no bid can slip in while it closes: a bid
		// placed before the lock either wins below or is refunded when the
		// bidder is outbid, and one placed after waits on this lock.
		locked, err := tx.Auctions.
			Where(ant.Eq(&models.Auctions.ID, auction.ID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		// A late bid pushed the end back: wait for the new end time
		if locked.EndsAt.After(time.Now()) {
			return errAuctionExtended
		}

		bids, err := tx.AuctionBids.
			Where(ant.Eq(&models.AuctionBids.AuctionID, auction.ID)).
			OrderByDesc(&models.AuctionBids.Price).
			All(ctx)
		if err != nil {
			return err
		}

		card, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, locked.CardID)).
			Single(ctx)
		if err != nil {
			return err
		}

		if len(bids) > 0 {
			// Give the card to the highest bidder, and their money to the seller
			latestBid := bids[0]
			logger.Info("bids found, giving to the highest bidder")
			message = fmt.Sprintf("Your auction ended and someone got it for : **%d**Ⱡ", latestBid.Price)
			text, err := s.auctionEndBidder(ctx, tx, locked, card, latestBid)
			if err != nil {
				return err
			}
			announceText = text
			return nil
		}

		// If no bids, give back to seller
		logger.Info("no bids, giving back to seller")
		message = "Your auction ended and no one bid on it..."
		return s.auctionEndNoBid(ctx, tx, locked, card)
	})
	switch {
	case errors.Is(err, errAuctionExtended):
		// Re-read the new end time: the transaction rolled back.
		ended, err := s.deps.DB.Auctions.
			Where(ant.Eq(&models.Auctions.ID, auction.ID)).
			Single(ctx)
		if err != nil {
			return err
		}
		return river.JobSnooze(time.Until(ended.EndsAt))
	case models.IsNotFound(err):
		// The auction vanished while it was closing; nothing left to settle.
		return nil
	case err != nil:
		logger.Error("failed to end auction", "err", err)
		return err
	}

	s.deps.Events.Send(events.RemoveAuction, auction.ID)

	// The sale is settled: announce it in the server the auction started
	// from. A DM start or a server without market announcements gets
	// nothing, and a failed announcement must not fail the job.
	if announceText != "" {
		announce.Market(ctx, s.deps.Discord, s.deps.DB, auction.GuildID,
			discord.NewMessageCreate().WithContent(announceText))
	}

	// The auction is closed: a failed DM must not fail the job
	if s.deps.Discord != nil {
		ch, err := s.deps.Discord.CreateDMChannel(snowflake.MustParse(auction.PlayerID))
		if err == nil {
			_, err = s.deps.Discord.CreateMessage(ch.ID(), discord.NewMessageCreate().WithContent(message))
		}
		if err != nil {
			logger.Warn("could not tell the seller their auction ended", "err", err)
		}
	}

	return nil
}

func (s *Service) auctionEndNoBid(ctx context.Context, tx *models.DB, auction *models.Auction, card *models.Card) error {
	if err := handOver(ctx, tx, card, auction.PlayerID); err != nil {
		return err
	}

	// The seller holds the card again: their collection check runs in a
	// savepoint of the end transaction, logged and never fatal.
	badges.Collect(ctx, tx, ledger.SourceAuction, auction.PlayerID, cards.Cards, time.Now())

	return tx.Auctions.DeleteByID(ctx, auction.ID)
}

// auctionEndBidder settles the sale: money to the seller, card to the
// winner. It returns the market announcement for the sale, to post once the
// transaction has committed.
func (s *Service) auctionEndBidder(ctx context.Context, tx *models.DB, auction *models.Auction, card *models.Card, latestBid *models.AuctionBid) (string, error) {
	// The settlement goes through the ledger: the winner's held bid pays
	// the seller, both sides recorded under the auction's ref. The seller
	// keeps the whole price; the market takes no cut here.
	if err := ledger.PayFromEscrow(ctx, tx, latestBid.PlayerID, auction.PlayerID, latestBid.Price, ledger.SourceAuction, ledger.WithRef(auction.ID.String())); err != nil {
		return "", err
	}
	if err := tx.UpdatePlayer(ctx, latestBid.PlayerID,
		ant.Dec(&models.Players.BackpackReservedSlots, 1),
	); err != nil {
		return "", err
	}

	if err := handOver(ctx, tx, card, latestBid.PlayerID); err != nil {
		return "", err
	}

	// The sale's own rows: the card's move to the winner and the win
	// itself, both under the auction's ref. The deltas stay zero: the
	// money is in the liens.change rows PayFromEscrow wrote.
	cardID := auction.CardID
	if err := ledger.Record(ctx, tx,
		ledger.Event{
			Kind:          ledger.KindCardMoved,
			Source:        ledger.SourceAuction,
			PlayerID:      latestBid.PlayerID,
			OtherPlayerID: auction.PlayerID,
			CardID:        &cardID,
			RefID:         auction.ID.String(),
			Data: map[string]any{
				"how":    "auction",
				"from":   auction.PlayerID,
				"type":   card.CardType,
				"rarity": card.Rarity,
			},
		},
		ledger.Event{
			Kind:          ledger.KindAuctionWon,
			Source:        ledger.SourceAuction,
			PlayerID:      latestBid.PlayerID,
			OtherPlayerID: auction.PlayerID,
			CardID:        &cardID,
			RefID:         auction.ID.String(),
			Data:          map[string]any{"price": latestBid.Price},
		},
	); err != nil {
		return "", err
	}

	// The card is the winner's: their collection check runs in a
	// savepoint of the end transaction, logged and never fatal.
	badges.Collect(ctx, tx, ledger.SourceAuction, latestBid.PlayerID, cards.Cards, time.Now())

	// Bids go with the auction (ON DELETE CASCADE)
	if err := tx.Auctions.DeleteByID(ctx, auction.ID); err != nil {
		return "", err
	}

	return fmt.Sprintf("%s sold to %s for **%d**Ⱡ", cardName(card), mention(latestBid.PlayerID), latestBid.Price), nil
}
