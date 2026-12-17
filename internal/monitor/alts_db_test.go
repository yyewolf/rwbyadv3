package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// seedTrade writes one liens-only trade the way internal/trades' accept
// transaction does, through the ledger helpers: the two liens.change rows
// ledger.Transfer records, each side naming the other under the trade's ref,
// plus the two trade.accepted rows saying what that side sent, got and gave.
// No cards move, so both sides' sent and got lists are empty, exactly as
// cardTypes produces them.
func seedTrade(t *testing.T, ctx context.Context, db *models.DB, ref, from, to string, liens int64) {
	t.Helper()

	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := ledger.Transfer(ctx, tx, from, to, liens, ledger.SourceTrade, ledger.WithRef(ref)); err != nil {
			return err
		}
		return ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindTradeAccepted,
				Source:        ledger.SourceTrade,
				PlayerID:      from,
				OtherPlayerID: to,
				RefID:         ref,
				Data:          map[string]any{"sent": []string{}, "got": []string{}, "liens": liens},
			},
			ledger.Event{
				Kind:          ledger.KindTradeAccepted,
				Source:        ledger.SourceTrade,
				PlayerID:      to,
				OtherPlayerID: from,
				RefID:         ref,
				Data:          map[string]any{"sent": []string{}, "got": []string{}, "liens": int64(0)},
			},
		)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// seedAuctionWin writes one auction sale the way the auctions' end
// transaction does: the winner's held bid pays the seller from escrow, and
// the card's move and the win are recorded under the auction's ref.
func seedAuctionWin(t *testing.T, ctx context.Context, db *models.DB, ref, winner, seller string, price int64) {
	t.Helper()

	cardID := uuid.New()
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := ledger.PayFromEscrow(ctx, tx, winner, seller, price, ledger.SourceAuction, ledger.WithRef(ref)); err != nil {
			return err
		}
		return ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindCardMoved,
				Source:        ledger.SourceAuction,
				PlayerID:      winner,
				OtherPlayerID: seller,
				CardID:        &cardID,
				RefID:         ref,
				Data: map[string]any{
					"how":    "auction",
					"from":   seller,
					"type":   "ruby",
					"rarity": 4,
				},
			},
			ledger.Event{
				Kind:          ledger.KindAuctionWon,
				Source:        ledger.SourceAuction,
				PlayerID:      winner,
				OtherPlayerID: seller,
				CardID:        &cardID,
				RefID:         ref,
				Data:          map[string]any{"price": price},
			},
		)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// seedCardTrade writes one pure-card trade the way internal/trades' accept
// transaction does: the two trade.accepted rows naming what each side sent
// and got, and the card.moved row handing the card to the receiver. No liens
// move, which ledger.Transfer records nothing for.
func seedCardTrade(t *testing.T, ctx context.Context, db *models.DB, ref, from, to, cardType string, rarity int) {
	t.Helper()

	cardID := uuid.New()
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindCardMoved,
				Source:        ledger.SourceTrade,
				PlayerID:      to,
				OtherPlayerID: from,
				CardID:        &cardID,
				RefID:         ref,
				Data: map[string]any{
					"how":    "trade",
					"from":   from,
					"type":   cardType,
					"rarity": rarity,
				},
			},
			ledger.Event{
				Kind:          ledger.KindTradeAccepted,
				Source:        ledger.SourceTrade,
				PlayerID:      from,
				OtherPlayerID: to,
				RefID:         ref,
				Data:          map[string]any{"sent": []string{cardType}, "got": []string{}, "liens": int64(0)},
			},
			ledger.Event{
				Kind:          ledger.KindTradeAccepted,
				Source:        ledger.SourceTrade,
				PlayerID:      to,
				OtherPlayerID: from,
				RefID:         ref,
				Data:          map[string]any{"sent": []string{}, "got": []string{cardType}, "liens": int64(0)},
			},
		); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// seedMarketSale writes one market sale the way web/market's PurchaseListing
// transaction does: the buyer pays the seller through the ledger, the card
// moves to the buyer, and one listing.sold row per side under the listing's
// ref carries the price, the market's fee and the card.
func seedMarketSale(t *testing.T, ctx context.Context, db *models.DB, ref, buyer, seller string, price int64) {
	t.Helper()

	cardID := uuid.New()
	fee := price * 135 / 1000
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := ledger.Transfer(ctx, tx, buyer, seller, price, ledger.SourceMarket, ledger.WithRef(ref)); err != nil {
			return err
		}
		return ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindCardMoved,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer,
				OtherPlayerID: seller,
				CardID:        &cardID,
				RefID:         ref,
				Data: map[string]any{
					"how":    "market",
					"from":   seller,
					"type":   "ruby",
					"rarity": 4,
				},
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      seller,
				OtherPlayerID: buyer,
				RefID:         ref,
				Data: map[string]any{
					"price":     price,
					"fee":       fee,
					"card_type": "ruby",
					"rarity":    4,
				},
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer,
				OtherPlayerID: seller,
				RefID:         ref,
				Data: map[string]any{
					"price":     price,
					"fee":       fee,
					"card_type": "ruby",
					"rarity":    4,
				},
			},
		)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// seedPlayerDay marks a player active on one UTC day.
func seedPlayerDay(t *testing.T, ctx context.Context, db *models.DB, playerID string, day time.Time) {
	t.Helper()

	if err := db.PlayerDays.Insert(ctx, &models.PlayerDay{
		Day:      day.UTC().Truncate(24 * time.Hour),
		PlayerID: playerID,
	}); err != nil {
		t.Fatal(err)
	}
}

// pairFlags reads every pair_flags row, ordered by giver then receiver for a
// stable comparison.
func pairFlags(t *testing.T, ctx context.Context, db *models.DB) []*models.PairFlag {
	t.Helper()

	flags, err := db.PairFlags.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return flags
}

// findFlag reads one ordered pair's row; nil when it is not stored.
func findFlag(t *testing.T, ctx context.Context, db *models.DB, giver, receiver string) *models.PairFlag {
	t.Helper()

	flag, err := db.PairFlags.Where(
		ant.Eq(&models.PairFlags.GiverID, giver),
		ant.Eq(&models.PairFlags.ReceiverID, receiver),
	).Single(ctx)
	if models.IsNotFound(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return flag
}

// TestComputeAltsFlagsFunnel: a fresh level-1 account sends 3×3,000 liens to
// a main with nothing back, and a balanced pair trades 6,000 each way. Only
// the funnel pair is stored, and its score tops 1.
func TestComputeAltsFlagsFunnel(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	// The alt holds 9,000 liens from its opening; openings are not income,
	// so the trades are everything it ever gave away.
	seedPlayer(t, ctx, db, "alts-alt", 9000, 0, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-main", 0, 0, 0, time.Now().UTC())
	for i := 1; i <= 3; i++ {
		seedTrade(t, ctx, db, fmt.Sprintf("alts-funnel-%d", i), "alts-alt", "alts-main", 3000)
	}

	// A balanced pair sends 6,000 each way: above MinFlow in both
	// directions, but nothing flows one way.
	seedPlayer(t, ctx, db, "alts-bal-a", 6000, 0, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-bal-b", 6000, 0, 0, time.Now().UTC())
	seedTrade(t, ctx, db, "alts-bal-ab", "alts-bal-a", "alts-bal-b", 6000)
	seedTrade(t, ctx, db, "alts-bal-ba", "alts-bal-b", "alts-bal-a", 6000)

	// The alt was active yesterday and on the window's first day, but not
	// today: days active counts the window's 30 completed UTC days, from its
	// first day through yesterday, exactly 30 of them.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	seedPlayerDay(t, ctx, db, "alts-alt", today)
	seedPlayerDay(t, ctx, db, "alts-alt", today.AddDate(0, 0, -1))
	seedPlayerDay(t, ctx, db, "alts-alt", today.AddDate(0, 0, -30))

	if err := ComputeAlts(ctx, db, time.Now().UTC()); err != nil {
		t.Fatalf("ComputeAlts: %v", err)
	}

	flags := pairFlags(t, ctx, db)
	if len(flags) != 1 {
		t.Fatalf("%d pair_flags rows, want only the funnel pair: %+v", len(flags), flags)
	}
	funnel := flags[0]
	if funnel.GiverID != "alts-alt" || funnel.ReceiverID != "alts-main" {
		t.Fatalf("the stored pair is %s → %s, want alts-alt → alts-main", funnel.GiverID, funnel.ReceiverID)
	}
	if funnel.GivenValue != 9000 {
		t.Errorf("GivenValue = %d, want 9000", funnel.GivenValue)
	}
	if funnel.ReceivedValue != 0 {
		t.Errorf("ReceivedValue = %d, want 0", funnel.ReceivedValue)
	}
	if funnel.Score <= 1 {
		t.Errorf("Score = %v, want > 1", funnel.Score)
	}
	// The giver's signals: the alt is brand new, level 1, active on two of
	// the window's 30 completed days.
	if funnel.GiverLevel != 1 {
		t.Errorf("GiverLevel = %d, want 1", funnel.GiverLevel)
	}
	if funnel.GiverAgeDays != 0 {
		t.Errorf("GiverAgeDays = %d, want 0", funnel.GiverAgeDays)
	}
	if funnel.GiverDaysActive != 2 {
		t.Errorf("GiverDaysActive = %d, want 2 (yesterday and the window's first day, not today)", funnel.GiverDaysActive)
	}

	// The reverse direction and both balanced directions are not stored.
	for _, pair := range [][2]string{
		{"alts-main", "alts-alt"},
		{"alts-bal-a", "alts-bal-b"},
		{"alts-bal-b", "alts-bal-a"},
	} {
		if got := findFlag(t, ctx, db, pair[0], pair[1]); got != nil {
			t.Errorf("pair %s → %s is stored with score %v, want no row", pair[0], pair[1], got.Score)
		}
	}
}

// TestComputeAltsAuctionOverpay: an auction win far above the card type's
// recent price counts only the overpay as given value. Two fair sales of the
// type set the window's median at 4,000Ⱡ; the 16,000Ⱡ win is then 12,000Ⱡ
// over. The fair buyers gave nothing beyond the card's value and are stored
// nowhere.
func TestComputeAltsAuctionOverpay(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	// The winners' bids sit in escrow, as real bids do.
	seedPlayer(t, ctx, db, "alts-seller", 0, 0, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-winner", 0, 16000, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-fair-1", 0, 4000, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-fair-2", 0, 4000, 0, time.Now().UTC())

	seedAuctionWin(t, ctx, db, "alts-auction-fair-1", "alts-fair-1", "alts-seller", 4000)
	seedAuctionWin(t, ctx, db, "alts-auction-fair-2", "alts-fair-2", "alts-seller", 4000)
	seedAuctionWin(t, ctx, db, "alts-auction-1", "alts-winner", "alts-seller", 16000)

	if err := ComputeAlts(ctx, db, time.Now().UTC()); err != nil {
		t.Fatalf("ComputeAlts: %v", err)
	}

	// The type's median price over the window is the fair 4,000Ⱡ, so the
	// 16,000Ⱡ win counts 12,000Ⱡ of overpay.
	if wantGiven := int64(12000); wantGiven < MinFlow {
		t.Fatalf("test setup: overpay %d fell below MinFlow %d", wantGiven, MinFlow)
	}

	flags := pairFlags(t, ctx, db)
	if len(flags) != 1 {
		t.Fatalf("%d pair_flags rows, want only the overpaying pair: %+v", len(flags), flags)
	}
	flag := flags[0]
	if flag.GiverID != "alts-winner" || flag.ReceiverID != "alts-seller" {
		t.Fatalf("the stored pair is %s → %s, want alts-winner → alts-seller", flag.GiverID, flag.ReceiverID)
	}
	if flag.GivenValue != 12000 {
		t.Errorf("GivenValue = %d, want the 12000 overpay", flag.GivenValue)
	}
	if flag.Score <= 1 {
		t.Errorf("Score = %v, want > 1", flag.Score)
	}

	// The fair buyers paid the card's median: no given value, no row.
	for _, giver := range []string{"alts-fair-1", "alts-fair-2"} {
		if got := findFlag(t, ctx, db, giver, "alts-seller"); got != nil {
			t.Errorf("the fair pair %s → alts-seller is stored with given %d, want no row", giver, got.GivenValue)
		}
	}
}

// TestComputeAltsTradeCards: a card handed over in a trade is worth its
// type's median sale price, falling back to the rarity default when the type
// has not sold in the window — here a rarity-4 card is worth
// rarityDefault[4], enough on its own to clear MinFlow.
func TestComputeAltsTradeCards(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	seedPlayer(t, ctx, db, "alts-card-alt", 0, 0, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-card-main", 0, 0, 0, time.Now().UTC())

	seedCardTrade(t, ctx, db, "alts-card-trade-1", "alts-card-alt", "alts-card-main", "ruby", 4)

	if err := ComputeAlts(ctx, db, time.Now().UTC()); err != nil {
		t.Fatalf("ComputeAlts: %v", err)
	}

	flag := findFlag(t, ctx, db, "alts-card-alt", "alts-card-main")
	if flag == nil {
		t.Fatal("the card trade's pair is not in pair_flags")
	}
	if flag.GivenValue != rarityDefault[4] {
		t.Errorf("GivenValue = %d, want the rarity default %d", flag.GivenValue, rarityDefault[4])
	}
	if flag.Score <= 1 {
		t.Errorf("Score = %v, want > 1", flag.Score)
	}
}

// TestComputeAltsSingleInflatedAuction: one auction of a type with no other
// sales in the window is scored against the rarity default, not against its
// own price — an inflated win cannot hide by being the only sale.
func TestComputeAltsSingleInflatedAuction(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	seedPlayer(t, ctx, db, "alts-lone-winner", 0, 60000, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-lone-seller", 0, 0, 0, time.Now().UTC())

	seedAuctionWin(t, ctx, db, "alts-auction-lone", "alts-lone-winner", "alts-lone-seller", 60000)

	if err := ComputeAlts(ctx, db, time.Now().UTC()); err != nil {
		t.Fatalf("ComputeAlts: %v", err)
	}

	wantGiven := int64(60000) - rarityDefault[4]
	flag := findFlag(t, ctx, db, "alts-lone-winner", "alts-lone-seller")
	if flag == nil {
		t.Fatalf("the inflated auction is not flagged (its overpay would be %d)", wantGiven)
	}
	if flag.GivenValue != wantGiven {
		t.Errorf("GivenValue = %d, want the %d overpay against the rarity default", flag.GivenValue, wantGiven)
	}
	if flag.Score <= 1 {
		t.Errorf("Score = %v, want > 1", flag.Score)
	}
}

// TestComputeAltsMarketOverpay: a market buy far above the card's value
// counts the overpay once, buyer → seller. With no other sales of the type
// in the window, the card's value is its rarity default — the sale's own
// price must not set the bar it is measured against.
func TestComputeAltsMarketOverpay(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	seedPlayer(t, ctx, db, "alts-market-buyer", 26000, 0, 0, time.Now().UTC())
	seedPlayer(t, ctx, db, "alts-market-seller", 0, 0, 0, time.Now().UTC())

	seedMarketSale(t, ctx, db, "alts-listing-1", "alts-market-buyer", "alts-market-seller", 26000)

	if err := ComputeAlts(ctx, db, time.Now().UTC()); err != nil {
		t.Fatalf("ComputeAlts: %v", err)
	}

	wantGiven := int64(26000) - rarityDefault[4]
	if wantGiven < MinFlow {
		t.Fatalf("test setup: overpay %d fell below MinFlow %d", wantGiven, MinFlow)
	}

	flags := pairFlags(t, ctx, db)
	if len(flags) != 1 {
		t.Fatalf("%d pair_flags rows, want only the buying pair: %+v", len(flags), flags)
	}
	flag := flags[0]
	if flag.GiverID != "alts-market-buyer" || flag.ReceiverID != "alts-market-seller" {
		t.Fatalf("the stored pair is %s → %s, want alts-market-buyer → alts-market-seller", flag.GiverID, flag.ReceiverID)
	}
	// Counted once: the two listing.sold rows under the listing's ref are
	// one sale.
	if flag.GivenValue != wantGiven {
		t.Errorf("GivenValue = %d, want the %d overpay counted once", flag.GivenValue, wantGiven)
	}
	if flag.Score <= 1 {
		t.Errorf("Score = %v, want > 1", flag.Score)
	}
}
