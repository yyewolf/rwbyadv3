package auctions

import (
	"context"
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// AuctionEndArgs closes an auction. The job is scheduled for the end time;
// a bid that extends the auction makes the job snooze until the new end.
type AuctionEndArgs struct {
	AuctionID uuid.UUID `json:"auction_id"`
}

func (AuctionEndArgs) Kind() string { return "auction_end" }

type auctionEndWorker struct {
	river.WorkerDefaults[AuctionEndArgs]
	cmd *auctionsCommand
}

func (w *auctionEndWorker) Work(ctx context.Context, job *river.Job[AuctionEndArgs]) error {
	return w.cmd.endAuction(ctx, job)
}

// scheduleAuctionEnd queues the end of an auction; inserting it twice is a no-op.
func (cmd *auctionsCommand) scheduleAuctionEnd(ctx context.Context, id uuid.UUID, endsAt time.Time) error {
	opts := jobs.Unique()
	opts.ScheduledAt = endsAt

	_, err := cmd.app.Jobs().Insert(ctx, AuctionEndArgs{AuctionID: id}, opts)

	return err
}

func (cmd *auctionsCommand) endAuction(ctx context.Context, job *river.Job[AuctionEndArgs]) error {
	auction, err := cmd.app.Db().Auctions.
		Where(ant.Eq(&models.Auctions.ID, job.Args.AuctionID)).
		IncludeOne(&models.Auctions.Card).
		Include(&models.Auctions.Bids, func(q *ant.Query[models.AuctionBid]) *ant.Query[models.AuctionBid] {
			return q.OrderByDesc(&models.AuctionBids.Price)
		}).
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

	logger := logrus.
		WithField("job", "auction_end").
		WithField("user_id", auction.PlayerID).
		WithField("auction_id", auction.ID)

	var message string

	if latestBid, ok := auction.GetLatestBid(); ok {
		// Give the card to the highest bidder, and their money to the seller
		logger.Info("bids found, giving to the highest bidder")
		err = cmd.auctionEndBidder(ctx, auction, latestBid)
		message = fmt.Sprintf("Your auction ended and someone got it for : **%d**Ⱡ", latestBid.Price)
	} else {
		// If no bids, give back to seller
		logger.Info("no bids, giving back to seller")
		err = cmd.auctionEndNoBid(ctx, auction)
		message = "Your auction ended and no one bid on it..."
	}
	if err != nil {
		logger.WithError(err).Error("failed to end auction")
		return err
	}

	utils.App.DispatchRemoveAuction(cmd.app, auction.ID)

	// The auction is closed: a failed DM must not fail the job
	c := cmd.app.Client()
	ch, err := c.Rest.CreateDMChannel(snowflake.MustParse(auction.PlayerID))
	if err == nil {
		_, err = c.Rest.CreateMessage(ch.ID(), discord.NewMessageCreate().WithContent(message))
	}
	if err != nil {
		logger.WithError(err).Warn("could not tell the seller their auction ended")
	}

	return nil
}

func (cmd *auctionsCommand) auctionEndNoBid(ctx context.Context, auction *models.Auction) error {
	return cmd.app.Db().Tx(ctx, func(tx *models.DB) error {
		// Card back to the seller
		auction.Card.Metadata.Location = "inventory"

		err := tx.UpdateCard(ctx, auction.CardID,
			ant.Set(&models.Cards.PlayerID, auction.PlayerID),
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, auction.Card.Metadata),
		)
		if err != nil {
			return err
		}

		return tx.Auctions.DeleteByID(ctx, auction.ID)
	})
}

func (cmd *auctionsCommand) auctionEndBidder(ctx context.Context, auction *models.Auction, latestBid *models.AuctionBid) error {
	return cmd.app.Db().Tx(ctx, func(tx *models.DB) error {
		// Money transfer
		err := tx.UpdatePlayer(ctx, latestBid.PlayerID,
			ant.Dec(&models.Players.LiensInAuction, latestBid.Price),
			ant.Dec(&models.Players.BackpackReservedSlots, 1),
		)
		if err != nil {
			return err
		}

		err = tx.UpdatePlayer(ctx, auction.PlayerID, ant.Inc(&models.Players.Liens, latestBid.Price))
		if err != nil {
			return err
		}

		// Card transfer
		auction.Card.Metadata.Location = "inventory"

		err = tx.UpdateCard(ctx, auction.CardID,
			ant.Set(&models.Cards.PlayerID, latestBid.PlayerID),
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, auction.Card.Metadata),
		)
		if err != nil {
			return err
		}

		// Bids go with the auction (ON DELETE CASCADE)
		return tx.Auctions.DeleteByID(ctx, auction.ID)
	})
}
