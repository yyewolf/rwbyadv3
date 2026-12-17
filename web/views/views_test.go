package views

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"uuid"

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

func TestEmptyListIsArray(t *testing.T) {
	got, _ := json.Marshal(ListingsAs(nil, Public))
	if string(got) != "[]" {
		t.Fatalf("got %s, want []", got)
	}
}

// TestCardViewCarriesEV: the card views carry the trained EV next to the
// IV as a decimal, and omit it at 0 like every other zero value.
func TestCardViewCarriesEV(t *testing.T) {
	got, err := json.Marshal(CardAs(&models.Card{IndividualValue: 71.23, EffortValue: 600}, Self))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"effort_value":6`) {
		t.Fatalf("got %s, want effort_value 6", got)
	}

	got, err = json.Marshal(CardAs(&models.Card{IndividualValue: 71.23}, Self))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "effort_value") {
		t.Fatalf("got %s, want no effort_value at 0", got)
	}
}
