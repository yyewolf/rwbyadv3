package auctions

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/ent"
	"github.com/yyewolf/rwbyadv3/ent/auction"
	"github.com/yyewolf/rwbyadv3/ent/auctionbid"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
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
	auction, err := cmd.app.Db().Auction.Query().
		Where(auction.ID(job.Args.AuctionID)).
		WithOwnedBy().
		WithBids(func(abq *ent.AuctionBidQuery) {
			abq.WithPlayer()
			abq.Order(auctionbid.ByPrice(sql.OrderDesc()))
		}).
		WithCard(func(cq *ent.CardQuery) {
			cq.WithStats()
		}).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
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

	if len(auction.Edges.Bids) == 0 {
		// If no bids, give back to seller
		logger.Info("no bids, giving back to seller")
		err = cmd.auctionEndNoBid(auction)
		if err != nil {
			logger.WithError(err).Error("failed to end auction")
			return err
		}

		return nil
	}

	// Check if the auction has any bids
	latestBid := auction.Edges.Bids[0]

	// If there are bids, give to the highest bidder and give the money back to the other bidders
	logger.Info("bids found, giving to the highest bidder")
	err = cmd.auctionEndBidder(auction, latestBid)
	if err != nil {
		logger.WithError(err).Error("failed to end auction")
		return err
	}

	return nil
}

func (cmd *auctionsCommand) auctionEndNoBid(auction *ent.Auction) error {
	err := ent.WithTx(context.Background(), cmd.app.Db(), func(tx *ent.Tx) error {
		// Card transfer
		card := auction.Edges.Card
		card.PlayerID = auction.PlayerID
		card.Available = true
		card.Metadata.Location = "inventory"

		card, err := tx.Card.UpdateOne(card).
			SetPlayerID(card.PlayerID).
			SetAvailable(card.Available).
			SetMetadata(card.Metadata).
			Save(context.Background())
		if err != nil {
			return err
		}

		err = tx.Auction.DeleteOne(auction).Exec(context.Background())
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return err
	}

	c := cmd.app.Client()
	ch, err := c.Rest.CreateDMChannel(snowflake.MustParse(auction.PlayerID))
	if err != nil {
		return err
	}
	_, err = c.Rest.CreateMessage(ch.ID(), discord.NewMessageCreate().WithContentf("Your auction ended and no one bid on it..."))
	return err
}

func (cmd *auctionsCommand) auctionEndBidder(auction *ent.Auction, latestBid *ent.AuctionBid) error {
	err := ent.WithTx(context.Background(), cmd.app.Db(), func(tx *ent.Tx) error {
		seller := auction.Edges.OwnedBy
		bidder := latestBid.Edges.Player

		// Money transfer
		bidder, err := tx.Player.UpdateOne(bidder).
			AddLiensInAuction(-1 * latestBid.Price).
			AddBackpackReservedSlots(-1).
			Save(context.Background())
		if err != nil {
			return err
		}

		seller, err = tx.Player.UpdateOne(seller).
			AddLiens(latestBid.Price).
			Save(context.Background())
		if err != nil {
			return err
		}

		// Card transfer
		card := auction.Edges.Card
		card.Metadata.Location = "inventory"

		card, err = tx.Card.UpdateOne(card).
			SetPlayerID(latestBid.PlayerID).
			SetAvailable(true).
			SetMetadata(card.Metadata).
			Save(context.Background())
		if err != nil {
			return err
		}

		_, err = tx.AuctionBid.
			Delete().
			Where(auctionbid.AuctionID(auction.ID)).
			Exec(context.Background())
		if err != nil {
			return err
		}

		err = tx.Auction.DeleteOne(auction).Exec(context.Background())
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Notify seller
	c := cmd.app.Client()
	ch, err := c.Rest.CreateDMChannel(snowflake.MustParse(auction.PlayerID))
	if err != nil {
		return err
	}
	_, err = c.Rest.CreateMessage(ch.ID(), discord.NewMessageCreate().WithContentf("Your auction ended and someone got it for : **%d**Ⱡ", latestBid.Price))
	return err
}
