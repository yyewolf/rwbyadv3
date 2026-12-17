package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens the TEST_DATABASE_URL database with every migration applied,
// the same pattern as the models DB tests.
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run last to first: the rows are deleted before the pool closes.
	t.Cleanup(pool.Close)
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := ant.Wrap[models.DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}

	return db
}

// newPlayer inserts a player with the given balances and records the opening
// events the monitoring migration writes for players who predate the ledger,
// so the supply rule SUM(liens_delta) == liens + liens_in_auction holds for
// every balance a test seeds.
func newPlayer(t *testing.T, ctx context.Context, db *models.DB, id string, liens, escrow, dust int64) {
	t.Helper()

	p := models.NewPlayer(id, id)
	p.Liens = liens
	p.LiensInAuction = escrow
	p.GoldStars = dust
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	var evs []Event
	if liens+escrow != 0 {
		evs = append(evs, Event{
			Kind: KindLiensOpening, Source: SourceOpening, PlayerID: id,
			LiensDelta: liens + escrow,
		})
	}
	if dust != 0 {
		evs = append(evs, Event{
			Kind: KindDustOpening, Source: SourceOpening, PlayerID: id,
			DustDelta: dust,
		})
	}
	if err := Record(ctx, db, evs...); err != nil {
		t.Fatal(err)
	}
}

// cleanupPlayers deletes the test players and their events after the test.
func cleanupPlayers(t *testing.T, db *models.DB, ids ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		for _, id := range ids {
			_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
			_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
		}
	})
}

// balanceOf reads one player's balances back.
func balanceOf(t *testing.T, ctx context.Context, db *models.DB, id string) (liens, escrow, dust int64) {
	t.Helper()

	p, err := db.Players.Find(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens, p.LiensInAuction, p.GoldStars
}

// eventsOf reads every event recorded for one player.
func eventsOf(t *testing.T, ctx context.Context, db *models.DB, id string) []*models.Event {
	t.Helper()

	evs, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return evs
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

// liensChangeOf picks the single liens.change event of a player's events.
func liensChangeOf(t *testing.T, evs []*models.Event) *models.Event {
	t.Helper()

	var found *models.Event
	for _, e := range evs {
		if e.Kind == string(KindLiensChange) {
			if found != nil {
				t.Fatalf("more than one liens.change event among %d events", len(evs))
			}
			found = e
		}
	}
	if found == nil {
		t.Fatalf("no liens.change event among %d events", len(evs))
	}
	return found
}

// TestLiensRecords runs against TEST_DATABASE_URL: Liens credits the wallet
// and writes one liens.change event with the source, the delta and the
// options, and empty OtherPlayerID / RefID come back as NULL.
func TestLiensRecords(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)

	playerID := "ledger-liens-test"
	otherID := "ledger-liens-other-test"
	newPlayer(t, ctx, db, playerID, 500, 0, 0)
	newPlayer(t, ctx, db, otherID, 0, 0, 0)
	cleanupPlayers(t, db, playerID, otherID)

	card := uuid.New()
	if err := Liens(ctx, db, playerID, 500, SourceDaily,
		WithOther(otherID), WithCard(card), WithRef("ledger-ref-1"), WithData("note", "paid"),
	); err != nil {
		t.Fatalf("Liens: %v", err)
	}

	liens, _, _ := balanceOf(t, ctx, db, playerID)
	if liens != 1000 {
		t.Fatalf("balance = %d, want 1000", liens)
	}

	evs := eventsOf(t, ctx, db, playerID)
	// One liens.change on top of the seeded opening event.
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2 (opening + change)", len(evs))
	}
	e := liensChangeOf(t, evs)
	if e.Source != string(SourceDaily) || e.LiensDelta != 500 {
		t.Fatalf("event = source %q, delta %+d; want daily, +500", e.Source, e.LiensDelta)
	}
	if e.OtherPlayerID == nil || *e.OtherPlayerID != otherID {
		t.Errorf("OtherPlayerID = %v, want %s", e.OtherPlayerID, otherID)
	}
	if e.CardID == nil || *e.CardID != card {
		t.Errorf("CardID = %v, want %s", e.CardID, card)
	}
	if e.RefID == nil || *e.RefID != "ledger-ref-1" {
		t.Errorf("RefID = %v, want ledger-ref-1", e.RefID)
	}
	if e.Data == nil {
		t.Error("Data is nil, want a non-nil map")
	} else {
		if e.Data["note"] != "paid" {
			t.Errorf("Data[note] = %v, want paid", e.Data["note"])
		}
		if len(e.Data) != 1 {
			t.Errorf("Data has %d entries, want 1", len(e.Data))
		}
	}
	if e.At.IsZero() {
		t.Error("At is zero, want the ledger to stamp it")
	}
}

// TestSpendLiensInsufficient runs against TEST_DATABASE_URL: a spend the
// wallet cannot cover changes nothing and records nothing.
func TestSpendLiensInsufficient(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)

	playerID := "ledger-spend-test"
	newPlayer(t, ctx, db, playerID, 100, 0, 0)
	cleanupPlayers(t, db, playerID)

	ok, err := SpendLiens(ctx, db, playerID, 150, SourceShop)
	if err != nil {
		t.Fatalf("SpendLiens: %v", err)
	}
	if ok {
		t.Fatal("SpendLiens returned true for an unaffordable price, want false")
	}

	liens, _, _ := balanceOf(t, ctx, db, playerID)
	if liens != 100 {
		t.Fatalf("balance = %d, want 100", liens)
	}
	if evs := eventsOf(t, ctx, db, playerID); len(evs) != 1 {
		t.Fatalf("got %d events (the opening one), want 1", len(evs))
	}
}

// TestEscrowKeepsSupply runs against TEST_DATABASE_URL: escrow moves liens
// between the wallet and LiensInAuction without touching the supply, and the
// settlement pays the seller out of the held bid, so for both players
// SUM(liens_delta) == liens + liens_in_auction at every step.
func TestEscrowKeepsSupply(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)

	bidder := "ledger-escrow-bidder-test"
	seller := "ledger-escrow-seller-test"
	newPlayer(t, ctx, db, bidder, 500, 0, 0)
	newPlayer(t, ctx, db, seller, 0, 0, 0)
	cleanupPlayers(t, db, bidder, seller)

	if err := Escrow(ctx, db, bidder, 200, SourceAuction); err != nil {
		t.Fatalf("Escrow: %v", err)
	}

	liens, escrow, _ := balanceOf(t, ctx, db, bidder)
	if liens != 300 || escrow != 200 {
		t.Fatalf("after escrow: liens %d, escrow %d; want 300 and 200", liens, escrow)
	}

	escrowEvents := eventsOf(t, ctx, db, bidder)
	if len(escrowEvents) != 2 {
		t.Fatalf("got %d events, want 2 (opening + escrow)", len(escrowEvents))
	}
	var e *models.Event
	for _, ev := range escrowEvents {
		if ev.Kind == string(KindLiensEscrow) {
			e = ev
		}
	}
	if e == nil {
		t.Fatal("no liens.escrow event recorded")
	}
	if e.LiensDelta != 0 {
		t.Errorf("escrow LiensDelta = %+d, want 0: escrow does not change the supply", e.LiensDelta)
	}
	if got := jsonFloat(t, e.Data["wallet"]); got != -200 {
		t.Errorf("escrow Data[wallet] = %v, want -200", e.Data["wallet"])
	}
	if got := jsonFloat(t, e.Data["escrow"]); got != 200 {
		t.Errorf("escrow Data[escrow] = %v, want 200", e.Data["escrow"])
	}

	if err := PayFromEscrow(ctx, db, bidder, seller, 200, SourceAuction); err != nil {
		t.Fatalf("PayFromEscrow: %v", err)
	}

	liens, escrow, _ = balanceOf(t, ctx, db, bidder)
	if liens != 300 || escrow != 0 {
		t.Fatalf("after pay: bidder liens %d, escrow %d; want 300 and 0", liens, escrow)
	}
	sellerLiens, sellerEscrow, _ := balanceOf(t, ctx, db, seller)
	if sellerLiens != 200 || sellerEscrow != 0 {
		t.Fatalf("after pay: seller liens %d, escrow %d; want 200 and 0", sellerLiens, sellerEscrow)
	}

	payeeEvent := liensChangeOf(t, eventsOf(t, ctx, db, seller))
	if payeeEvent.LiensDelta != 200 || payeeEvent.OtherPlayerID == nil || *payeeEvent.OtherPlayerID != bidder {
		t.Errorf("seller row = delta %+d, other %v; want +200, %s",
			payeeEvent.LiensDelta, payeeEvent.OtherPlayerID, bidder)
	}

	// The supply rule: for every player SUM(liens_delta) == liens +
	// liens_in_auction, escrow moves carry a zero delta and the settlement
	// is one row per side.
	for _, id := range []string{bidder, seller} {
		sum := int64(0)
		for _, ev := range eventsOf(t, ctx, db, id) {
			sum += ev.LiensDelta
		}
		liens, escrow, _ := balanceOf(t, ctx, db, id)
		if sum != liens+escrow {
			t.Errorf("%s: SUM(liens_delta) = %d, liens + liens_in_auction = %d", id, sum, liens+escrow)
		}
	}
}

// TestTransferPair runs against TEST_DATABASE_URL: a transfer writes one row
// per side, each naming the other player.
func TestTransferPair(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)

	from := "ledger-transfer-from-test"
	to := "ledger-transfer-to-test"
	newPlayer(t, ctx, db, from, 500, 0, 0)
	newPlayer(t, ctx, db, to, 0, 0, 0)
	cleanupPlayers(t, db, from, to)

	if err := Transfer(ctx, db, from, to, 300, SourceTrade, WithRef("ledger-trade-1")); err != nil {
		t.Fatalf("Transfer: %v", err)
	}

	fromLiens, _, _ := balanceOf(t, ctx, db, from)
	if fromLiens != 200 {
		t.Fatalf("sender balance = %d, want 200", fromLiens)
	}
	toLiens, _, _ := balanceOf(t, ctx, db, to)
	if toLiens != 300 {
		t.Fatalf("receiver balance = %d, want 300", toLiens)
	}

	sent := liensChangeOf(t, eventsOf(t, ctx, db, from))
	if sent.LiensDelta != -300 || sent.OtherPlayerID == nil || *sent.OtherPlayerID != to {
		t.Errorf("sender row = delta %+d, other %v; want -300, %s",
			sent.LiensDelta, sent.OtherPlayerID, to)
	}
	if sent.RefID == nil || *sent.RefID != "ledger-trade-1" {
		t.Errorf("sender RefID = %v, want ledger-trade-1", sent.RefID)
	}

	received := liensChangeOf(t, eventsOf(t, ctx, db, to))
	if received.LiensDelta != 300 || received.OtherPlayerID == nil || *received.OtherPlayerID != from {
		t.Errorf("receiver row = delta %+d, other %v; want +300, %s",
			received.LiensDelta, received.OtherPlayerID, from)
	}
}

// TestRollbackDropsEvent runs against TEST_DATABASE_URL: a transaction that
// fails after a ledger call leaves neither the event nor the balance change
// behind.
func TestRollbackDropsEvent(t *testing.T) {
	ctx := t.Context()
	db := testDB(t)

	playerID := "ledger-rollback-test"
	newPlayer(t, ctx, db, playerID, 500, 0, 0)
	cleanupPlayers(t, db, playerID)

	rollback := errors.New("rollback: ledger test")
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := Liens(ctx, tx, playerID, 500, SourceDaily); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("Tx error = %v, want %v", err, rollback)
	}

	liens, _, _ := balanceOf(t, ctx, db, playerID)
	if liens != 500 {
		t.Fatalf("balance = %d, want 500", liens)
	}
	if evs := eventsOf(t, ctx, db, playerID); len(evs) != 1 {
		t.Fatalf("got %d events (the opening one), want 1: the liens.change row must have rolled back", len(evs))
	}
}
