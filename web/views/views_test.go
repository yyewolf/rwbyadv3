package views

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The frontend reads these exact keys.
func TestPublicAuctionJSON(t *testing.T) {
	cardID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	auctionID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	endsAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	auction := &models.Auction{
		ID:       auctionID,
		CardID:   cardID,
		EndsAt:   endsAt,
		PlayerID: "1",
		OwnedBy:  &models.Player{ID: "1", Username: "seller", Liens: 500},
		Card: &models.Card{
			ID:              cardID,
			CardType:        "ruby",
			Level:           3,
			Rarity:          2,
			IndividualValue: 51.5,
			Position:        4,
			Type:            &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "rwby"},
		},
		Bids: []models.AuctionBid{{AuctionID: auctionID, PlayerID: "2", Price: 120, Player: &models.Player{ID: "2", Username: "bidder"}}},
	}

	got, err := json.Marshal(AuctionAs(auction, Public))
	if err != nil {
		t.Fatal(err)
	}

	want := `{"id":"00000000-0000-0000-0000-000000000002",` +
		`"card_id":"00000000-0000-0000-0000-000000000001",` +
		`"ends_at":"2026-01-02T03:04:05Z",` +
		`"edges":{` +
		`"owned_by":{"id":"1"},` +
		`"card":{"id":"00000000-0000-0000-0000-000000000001","card_type":"ruby","level":3,"rarity":2,"individual_value":51.5,` +
		`"edges":{"type":{"id":"ruby","name":"Ruby Rose"}}},` +
		`"bids":[{"auction_id":"00000000-0000-0000-0000-000000000002","price":120,"edges":{"player":{"id":"2"}}}]` +
		`}}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestSelfCardJSON(t *testing.T) {
	card := &models.Card{CardType: "ruby", Position: 4, Available: true, ExperiencePoints: 7, PlayerID: "1"}

	got, err := json.Marshal(CardAs(card, Self))
	if err != nil {
		t.Fatal(err)
	}

	want := `{"player_id":"1","card_type":"ruby","position":4,"available":true,"experience_points":7}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEmptyListIsNull(t *testing.T) {
	got, _ := json.Marshal(ListingsAs(nil, Public))
	if string(got) != "null" {
		t.Fatalf("got %s, want null", got)
	}
}
