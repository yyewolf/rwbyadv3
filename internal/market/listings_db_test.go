package market

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestListingSaleRecords runs a market purchase against TEST_DATABASE_URL:
// the sale records one card.moved for the buyer and one listing.sold row
// per side, each carrying the listing's price.
func TestListingSaleRecords(t *testing.T) {
	s := testService(t)
	db, ctx := s.deps.DB, t.Context()

	seller := newPlayer(t, db, 0)
	buyer := newPlayer(t, db, 500)
	card := newCard(t, db, seller, false)
	listing := &models.Listing{PlayerID: seller.ID, CardID: card.ID, Price: 100}
	if err := db.Listings.Insert(ctx, listing); err != nil {
		t.Fatal(err)
	}

	if err := s.Buy(ctx, buyer, listing.ID); err != nil {
		t.Fatalf("Buy: %v", err)
	}

	buyerEvents, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, buyer.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sellerEvents, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, seller.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var moved []*models.Event
	for _, e := range buyerEvents {
		if e.Kind == string(ledger.KindCardMoved) {
			moved = append(moved, e)
		}
	}
	if len(moved) != 1 {
		t.Fatalf("%d card.moved events for the buyer, want 1", len(moved))
	}
	m := moved[0]
	if m.CardID == nil || *m.CardID != card.ID {
		t.Errorf("card.moved CardID = %v, want %s", m.CardID, card.ID)
	}
	if m.OtherPlayerID == nil || *m.OtherPlayerID != seller.ID {
		t.Errorf("card.moved OtherPlayerID = %v, want %s", m.OtherPlayerID, seller.ID)
	}
	if m.Data["how"] != "market" || m.Data["from"] != seller.ID {
		t.Errorf("card.moved data = %v, want how market, from %s", m.Data, seller.ID)
	}
	if m.Data["type"] != "ruby" {
		t.Errorf("card.moved data.type = %v, want ruby", m.Data["type"])
	}

	var soldFor, soldBy []*models.Event
	for _, e := range sellerEvents {
		if e.Kind == string(ledger.KindListingSold) {
			soldFor = append(soldFor, e)
		}
	}
	for _, e := range buyerEvents {
		if e.Kind == string(ledger.KindListingSold) {
			soldBy = append(soldBy, e)
		}
	}
	if len(soldFor) != 1 || len(soldBy) != 1 {
		t.Fatalf("%d listing.sold rows for the seller and %d for the buyer, want one of each",
			len(soldFor), len(soldBy))
	}
	for _, e := range []*models.Event{soldFor[0], soldBy[0]} {
		if got := jsonFloat(t, e.Data["price"]); got != 100 {
			t.Errorf("listing.sold data.price = %v, want 100", got)
		}
		wantFee := float64(100 - SellerShare(100))
		if got := jsonFloat(t, e.Data["fee"]); got != wantFee {
			t.Errorf("listing.sold data.fee = %v, want %v", got, wantFee)
		}
	}
	if soldFor[0].OtherPlayerID == nil || *soldFor[0].OtherPlayerID != buyer.ID {
		t.Errorf("seller row OtherPlayerID = %v, want %s", soldFor[0].OtherPlayerID, buyer.ID)
	}
	if soldBy[0].OtherPlayerID == nil || *soldBy[0].OtherPlayerID != seller.ID {
		t.Errorf("buyer row OtherPlayerID = %v, want %s", soldBy[0].OtherPlayerID, seller.ID)
	}
}

// TestListAndUnlist puts the selected card up for sale and takes it back: it
// leaves the inventory and the selection, then only the inventory gets it.
func TestListAndUnlist(t *testing.T) {
	s := testService(t)
	db, ctx := s.deps.DB, t.Context()
	seller := newPlayer(t, db, 0)
	card := newCard(t, db, seller, true)
	seller.SelectedCardID = &card.ID
	if err := db.UpdatePlayer(ctx, seller.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}

	listing, err := s.List(ctx, seller, card, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := cardOf(t, db, card.ID); got.Available || got.Metadata.Location != "listings" {
		t.Errorf("listed card = available %v at %q", got.Available, got.Metadata.Location)
	}
	if got := playerOf(t, db, seller.ID); got.SelectedCardID != nil {
		t.Error("the listed card is still selected")
	}
	if _, err := s.List(ctx, seller, card, 100); !errors.Is(err, models.ErrCardUnavailable) {
		t.Errorf("listing it twice = %v, want ErrCardUnavailable", err)
	}

	listing.Card = card
	if err := s.Unlist(ctx, listing); err != nil {
		t.Fatal(err)
	}
	if got := cardOf(t, db, card.ID); !got.Available || got.Metadata.Location != "inventory" {
		t.Errorf("unlisted card = available %v at %q", got.Available, got.Metadata.Location)
	}
	if err := s.Unlist(ctx, listing); !errors.Is(err, ErrListingGone) {
		t.Errorf("unlisting it twice = %v, want ErrListingGone", err)
	}
}

// TestBuyRefuses: a buyer short of liens or slots leaves the listing up.
func TestBuyRefuses(t *testing.T) {
	s := testService(t)
	db, ctx := s.deps.DB, t.Context()
	seller := newPlayer(t, db, 0)
	card := newCard(t, db, seller, true)
	listing, err := s.List(ctx, seller, card, 100)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Buy(ctx, seller, listing.ID); !errors.Is(err, ErrOwnSale) {
		t.Errorf("the seller buying their own listing = %v, want ErrOwnSale", err)
	}
	if err := s.Buy(ctx, newPlayer(t, db, 99), listing.ID); !errors.Is(err, ErrNotEnoughLiens) {
		t.Errorf("poor buyer = %v, want ErrNotEnoughLiens", err)
	}
	full := newPlayer(t, db, 500)
	if err := db.UpdatePlayer(ctx, full.ID, ant.Set(&models.Players.BackpackReservedSlots, int64(testBackpack))); err != nil {
		t.Fatal(err)
	}
	if err := s.Buy(ctx, full, listing.ID); !errors.Is(err, ErrNotEnoughSlots) {
		t.Errorf("full buyer = %v, want ErrNotEnoughSlots", err)
	}
	if got := cardOf(t, db, card.ID); got.PlayerID != seller.ID {
		t.Error("a refused sale moved the card")
	}

	if err := s.Buy(ctx, newPlayer(t, db, 100), listing.ID); err != nil {
		t.Errorf("the listing did not survive the refusals: %v", err)
	}
	if err := s.Buy(ctx, newPlayer(t, db, 100), listing.ID); !errors.Is(err, ErrListingGone) {
		t.Errorf("second buyer = %v, want ErrListingGone", err)
	}
}

// jsonFloat reads a number out of a jsonb column: ant decodes numbers in a
// map[string]any as json.Number, so an interface holds text until converted.
func jsonFloat(t *testing.T, v any) float64 {
	t.Helper()

	number, ok := v.(json.Number)
	if !ok {
		t.Fatalf("got %T(%v) from jsonb, want a JSON number", v, v)
	}
	out, err := number.Float64()
	if err != nil {
		t.Fatalf("%v is not a number: %v", number, err)
	}
	return out
}
