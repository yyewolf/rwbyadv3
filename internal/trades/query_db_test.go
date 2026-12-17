package trades

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestCardInOpenTrade(t *testing.T) {
	db := testDB(t)
	a := newPlayer(t, db, 0)
	b := newPlayer(t, db, 0)

	cardA := newCard(t, db, a.ID, true)
	cardB := newCard(t, db, b.ID, true)
	other := newCard(t, db, a.ID, true)

	// The open offer: a gives cardA, b gives cardB back.
	open := &models.Trade{
		InitiatorID:  a.ID,
		ReceiverID:   b.ID,
		Status:       models.TradePending,
		ExpiresAt:    testNow.Add(time.Hour),
		OfferCards:   []string{cardA.String()},
		ReceiveCards: []string{cardB.String()},
	}
	if err := db.Trades.Insert(t.Context(), open); err != nil {
		t.Fatal(err)
	}

	// A pending, unexpired trade offering card A is open for the initiator.
	if got, err := CardInOpenTrade(t.Context(), db, a.ID, cardA, testNow); err != nil || !got {
		t.Fatalf("offered card in an open trade = %v, %v; want true", got, err)
	}

	// The receiver's card in ReceiveCards is open for the receiver.
	if got, err := CardInOpenTrade(t.Context(), db, b.ID, cardB, testNow); err != nil || !got {
		t.Fatalf("received card in an open trade = %v, %v; want true", got, err)
	}

	// The other party's offered card is not in this player's lists.
	if got, err := CardInOpenTrade(t.Context(), db, b.ID, cardA, testNow); err != nil || got {
		t.Fatalf("the other player's offered card = %v, %v; want false", got, err)
	}

	// A card in neither list is not.
	if got, err := CardInOpenTrade(t.Context(), db, a.ID, other, testNow); err != nil || got {
		t.Fatalf("card in neither list = %v, %v; want false", got, err)
	}

	// A pending but expired trade is not open.
	cardX := newCard(t, db, a.ID, true)
	expired := &models.Trade{
		InitiatorID: a.ID,
		ReceiverID:  b.ID,
		Status:      models.TradePending,
		ExpiresAt:   testNow.Add(-time.Hour),
		OfferCards:  []string{cardX.String()},
	}
	if err := db.Trades.Insert(t.Context(), expired); err != nil {
		t.Fatal(err)
	}
	if got, err := CardInOpenTrade(t.Context(), db, a.ID, cardX, testNow); err != nil || got {
		t.Fatalf("card in an expired trade = %v, %v; want false", got, err)
	}

	// A declined trade is not open either.
	cardY := newCard(t, db, a.ID, true)
	declined := &models.Trade{
		InitiatorID: a.ID,
		ReceiverID:  b.ID,
		Status:      models.TradeDeclined,
		ExpiresAt:   testNow.Add(time.Hour),
		OfferCards:  []string{cardY.String()},
	}
	if err := db.Trades.Insert(t.Context(), declined); err != nil {
		t.Fatal(err)
	}
	if got, err := CardInOpenTrade(t.Context(), db, a.ID, cardY, testNow); err != nil || got {
		t.Fatalf("card in a declined trade = %v, %v; want false", got, err)
	}
}
