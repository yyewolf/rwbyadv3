package market

import (
	"errors"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// wallet checks what a player can spend, what their bids hold, and the slots
// those bids reserve.
func wallet(t *testing.T, db *models.DB, who string, p *models.Player, liens, held, slots int64) {
	t.Helper()
	got := playerOf(t, db, p.ID)
	if got.Liens != liens || got.LiensInAuction != held || got.BackpackReservedSlots != slots {
		t.Errorf("%s has %d Ⱡ, %d held, %d slots reserved; want %d, %d, %d",
			who, got.Liens, got.LiensInAuction, got.BackpackReservedSlots, liens, held, slots)
	}
}

// startAuction puts a new player's card up for that long.
func startAuction(t *testing.T, s *Service, runs time.Duration) (*models.Player, *models.Card, *models.Auction) {
	t.Helper()
	seller := newPlayer(t, s.deps.DB, 0)
	card := newCard(t, s.deps.DB, seller, true)
	auction, err := s.StartAuction(t.Context(), seller, card, runs, nil)
	if err != nil {
		t.Fatal(err)
	}
	return seller, card, auction
}

// runOut makes an auction's time come.
func runOut(t *testing.T, s *Service, auction *models.Auction) {
	t.Helper()
	if _, err := s.deps.DB.Auctions.
		Where(ant.Eq(&models.Auctions.ID, auction.ID)).
		Update(t.Context(), ant.Set(&models.Auctions.EndsAt, time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
}

// TestAuctionSettles follows the money through a whole auction: a bid holds
// it, a higher bid frees it, and the end pays the seller and moves the card.
func TestAuctionSettles(t *testing.T) {
	s := testService(t)
	db, ctx := s.deps.DB, t.Context()
	seller, card, auction := startAuction(t, s, 24*time.Hour)
	first, second := newPlayer(t, db, 500), newPlayer(t, db, 500)

	if err := s.Bid(ctx, first, auction.ID, 100); err != nil {
		t.Fatal(err)
	}
	wallet(t, db, "first bidder", first, 400, 100, 1)

	if err := s.Bid(ctx, second, auction.ID, 200); err != nil {
		t.Fatal(err)
	}
	wallet(t, db, "outbid bidder", first, 500, 0, 0)
	wallet(t, db, "highest bidder", second, 300, 200, 1)

	if err := s.endAuction(ctx, auction.ID); err == nil {
		t.Fatal("the auction ended before its time")
	}
	wallet(t, db, "highest bidder, before the end", second, 300, 200, 1)

	runOut(t, s, auction)
	if err := s.endAuction(ctx, auction.ID); err != nil {
		t.Fatal(err)
	}
	wallet(t, db, "seller", seller, 200, 0, 0)
	wallet(t, db, "winner", second, 300, 0, 0)
	if got := cardOf(t, db, card.ID); got.PlayerID != second.ID || !got.Available || got.Metadata.Location != "inventory" {
		t.Errorf("sold card = %s's, available %v at %q", got.PlayerID, got.Available, got.Metadata.Location)
	}

	// A retried job finds nothing left to settle.
	if err := s.endAuction(ctx, auction.ID); err != nil {
		t.Fatal(err)
	}
	wallet(t, db, "seller, after a retry", seller, 200, 0, 0)
}

func TestAuctionWithoutBidsGivesTheCardBack(t *testing.T) {
	s := testService(t)
	seller, card, auction := startAuction(t, s, time.Hour)
	if got := cardOf(t, s.deps.DB, card.ID); got.Available || got.Metadata.Location != "auctions" {
		t.Errorf("auctioned card = available %v at %q", got.Available, got.Metadata.Location)
	}

	runOut(t, s, auction)
	if err := s.endAuction(t.Context(), auction.ID); err != nil {
		t.Fatal(err)
	}
	if got := cardOf(t, s.deps.DB, card.ID); got.PlayerID != seller.ID || !got.Available {
		t.Errorf("unsold card = %s's, available %v", got.PlayerID, got.Available)
	}
}

func TestBidRefuses(t *testing.T) {
	s := testService(t)
	db, ctx := s.deps.DB, t.Context()
	seller, _, auction := startAuction(t, s, 24*time.Hour)
	bidder := newPlayer(t, db, 500)

	if err := s.Bid(ctx, seller, auction.ID, 100); !errors.Is(err, ErrOwnSale) {
		t.Errorf("the seller bidding on their own auction = %v, want ErrOwnSale", err)
	}

	if err := s.Bid(ctx, bidder, auction.ID, 49); !errors.Is(err, ErrBidTooLow) {
		t.Errorf("a bid under the floor = %v, want ErrBidTooLow", err)
	}
	if err := s.Bid(ctx, bidder, auction.ID, 501); !errors.Is(err, ErrNotEnoughLiens) {
		t.Errorf("a bid over the wallet = %v, want ErrNotEnoughLiens", err)
	}
	full := newPlayer(t, db, 500)
	if err := db.UpdatePlayer(ctx, full.ID, ant.Set(&models.Players.BackpackReservedSlots, int64(testBackpack))); err != nil {
		t.Fatal(err)
	}
	if err := s.Bid(ctx, full, auction.ID, 100); !errors.Is(err, ErrNotEnoughSlots) {
		t.Errorf("a bid with a full backpack = %v, want ErrNotEnoughSlots", err)
	}
	wallet(t, db, "refused bidder", bidder, 500, 0, 0)

	runOut(t, s, auction)
	if err := s.Bid(ctx, bidder, auction.ID, 100); !errors.Is(err, ErrAuctionGone) {
		t.Errorf("a bid after the end = %v, want ErrAuctionGone", err)
	}
}

// TestLateBidExtends: a bid in the last ten minutes pushes the end back.
func TestLateBidExtends(t *testing.T) {
	s := testService(t)
	_, _, auction := startAuction(t, s, time.Minute)
	if err := s.Bid(t.Context(), newPlayer(t, s.deps.DB, 500), auction.ID, 100); err != nil {
		t.Fatal(err)
	}
	got, err := s.deps.DB.Auctions.Find(t.Context(), auction.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TimeExtensions != 1 || got.EndsAt.Sub(auction.EndsAt).Round(time.Second) != 10*time.Minute {
		t.Errorf("%d extensions, end moved by %v; want 1 and 10m", got.TimeExtensions, got.EndsAt.Sub(auction.EndsAt))
	}
}
