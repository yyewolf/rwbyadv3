package trades

import (
	"context"
	"testing"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestTradeAcceptRecordsBothSides runs against TEST_DATABASE_URL: a trade
// carrying liens records one liens.change row per side, both tagged with the
// trade's ref and naming the other player, so a per-player sum of the deltas
// follows the balances.
func TestTradeAcceptRecordsBothSides(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 500)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 300, 0)

	t.Cleanup(func() {
		ctx := context.Background()
		for _, id := range []string{a.ID, b.ID} {
			_, _ = s.DB.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		}
	})

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); err != nil {
		t.Fatal(err)
	}

	rows := tradeLiensRows(t, s.DB, a.ID, b.ID)
	if len(rows) != 2 {
		t.Fatalf("got %d liens.change/trade rows, want 2", len(rows))
	}

	var sent, received *models.Event
	for _, e := range rows {
		if e.LiensDelta < 0 {
			sent = e
		} else {
			received = e
		}
	}
	if sent == nil || received == nil {
		t.Fatalf("rows are %+d and %+d, want one negative and one positive",
			rows[0].LiensDelta, rows[1].LiensDelta)
	}

	if sent.PlayerID != a.ID || sent.LiensDelta != -300 {
		t.Errorf("sender row = %s %+d, want %s -300", sent.PlayerID, sent.LiensDelta, a.ID)
	}
	if received.PlayerID != b.ID || received.LiensDelta != 300 {
		t.Errorf("receiver row = %s %+d, want %s +300", received.PlayerID, received.LiensDelta, b.ID)
	}

	// Each side names the other player and the trade.
	if sent.OtherPlayerID == nil || *sent.OtherPlayerID != b.ID ||
		received.OtherPlayerID == nil || *received.OtherPlayerID != a.ID {
		t.Errorf("other_player_id = %v / %v, want %s / %s",
			sent.OtherPlayerID, received.OtherPlayerID, b.ID, a.ID)
	}
	for _, e := range []*models.Event{sent, received} {
		if e.RefID == nil || *e.RefID != tr.ID.String() {
			t.Errorf("RefID = %v, want the trade id %s", e.RefID, tr.ID)
		}
	}
}

// tradeLiensRows picks the liens.change rows with source trade recorded for
// the two players.
func tradeLiensRows(t *testing.T, db *models.DB, ids ...string) []*models.Event {
	t.Helper()
	ctx := t.Context()

	var rows []*models.Event
	for _, id := range ids {
		evs, err := db.Events.Where(
			ant.Eq(&models.Events.PlayerID, id),
			ant.Eq(&models.Events.Kind, string(ledger.KindLiensChange)),
			ant.Eq(&models.Events.Source, string(ledger.SourceTrade)),
		).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, evs...)
	}
	return rows
}
