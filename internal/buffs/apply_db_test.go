package buffs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// idSeq keeps player ids unique when two are made in the same instant.
var idSeq atomic.Int64

// testDB opens the shared test database: TEST_DATABASE_URL=postgres://...
// Rows a test inserts are removed again by its cleanups, so the suite stays
// repeatable on a database other tests also use.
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
	t.Cleanup(pool.Close)

	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// newBuffist makes a player with the given Dust and an available card at
// the given buff count, removed again when the test ends.
func newBuffist(t *testing.T, db *models.DB, dust int64, buffs int) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// the other DB tests: whichever runs first writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(strconv.FormatInt(time.Now().UnixNano()+idSeq.Add(1), 10), "buffs-db-test")
	p.Dust = dust
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	// Cleanup is registered before the fallible card insert: a leftover
	// player must never survive a failed run on the shared database.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.InitiatorID, p.ID)).Delete(ctx)
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.ReceiverID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})

	card := &models.Card{
		PlayerID:        p.ID,
		CardType:        "ruby",
		Available:       true,
		Level:           50,
		Rarity:          2,
		Buffs:           buffs,
		IndividualValue: 80,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	return p, card
}

// dustOf reads a player's dust balance back from the database.
func dustOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()
	p, err := db.Players.Find(t.Context(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return p.Dust
}

// reloadCard reads the card back from the database.
func reloadCard(t *testing.T, db *models.DB, card *models.Card) *models.Card {
	t.Helper()
	got, err := db.Cards.Find(t.Context(), card.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// eventsOfKind counts the player's ledger events of one kind.
func eventsOfKind(t *testing.T, db *models.DB, playerID string, kind string) []*models.Event {
	t.Helper()
	evs, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, playerID),
		ant.Eq(&models.Events.Kind, kind),
	).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

// dataOf reads one key out of a recorded event's jsonb data: ant decodes
// the numbers as json.Number, so an interface holds text until converted.
func dataOf(t *testing.T, ev *models.Event, key string) float64 {
	t.Helper()
	number, ok := ev.Data[key].(json.Number)
	if !ok {
		t.Fatalf("event %s data[%s] = %T(%v), want a JSON number", ev.Kind, key, ev.Data[key], ev.Data[key])
	}
	out, err := number.Float64()
	if err != nil {
		t.Fatalf("event %s data[%s] = %v is not a number", ev.Kind, key, err)
	}
	return out
}

// TestApplyBuffsAndSpends: a successful apply adds one buff, takes the
// price and records both the money and the buff in the ledger.
func TestApplyBuffsAndSpends(t *testing.T) {
	db := testDB(t)
	p, card := newBuffist(t, db, 10, 0)

	res, err := Apply(t.Context(), db, p.ID, card.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Price != 3 {
		t.Errorf("price = %d, want 3", res.Price)
	}
	if res.Dust != 7 {
		t.Errorf("dust after = %d, want 7", res.Dust)
	}
	if res.Card == nil || res.Card.Buffs != 1 {
		t.Errorf("result card = %+v, want one buff", res.Card)
	}

	if got := reloadCard(t, db, card); got.Buffs != 1 {
		t.Errorf("card buffs = %d, want 1", got.Buffs)
	}
	if got := dustOf(t, db, p.ID); got != 7 {
		t.Errorf("dust = %d, want 7", got)
	}

	spendings := eventsOfKind(t, db, p.ID, "dust.change")
	if len(spendings) != 1 {
		t.Fatalf("%d dust.change rows, want 1", len(spendings))
	}
	if spendings[0].Source != "buff" || spendings[0].DustDelta != -3 {
		t.Errorf("dust.change = source %q delta %d, want source buff delta -3",
			spendings[0].Source, spendings[0].DustDelta)
	}

	buffed := eventsOfKind(t, db, p.ID, "card.buffed")
	if len(buffed) != 1 {
		t.Fatalf("%d card.buffed rows, want 1", len(buffed))
	}
	ev := buffed[0]
	if ev.Source != "buff" {
		t.Errorf("card.buffed source = %q, want buff", ev.Source)
	}
	if ev.CardID == nil || *ev.CardID != card.ID {
		t.Errorf("card.buffed card = %v, want %s", ev.CardID, card.ID)
	}
	if got := dataOf(t, ev, "buffs_before"); got != 0 {
		t.Errorf("buffs_before = %v, want 0", got)
	}
	if got := dataOf(t, ev, "buffs_after"); got != 1 {
		t.Errorf("buffs_after = %v, want 1", got)
	}
	if got := dataOf(t, ev, "price"); got != 3 {
		t.Errorf("price = %v, want 3", got)
	}
}

// TestApplyRefusals: every refusal leaves the balance, the card and the
// ledger untouched.
func TestApplyRefusals(t *testing.T) {
	t.Run("at the cap", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 3)

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 3); !errors.Is(err, ErrMaxBuffs) {
			t.Fatalf("err = %v, want ErrMaxBuffs", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
		if got := reloadCard(t, db, card); got.Buffs != 3 {
			t.Errorf("card buffs = %d, want 3", got.Buffs)
		}
	})

	t.Run("not enough dust", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 2, 0)

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrNotEnoughDust) {
			t.Fatalf("err = %v, want ErrNotEnoughDust", err)
		}
		if got := dustOf(t, db, p.ID); got != 2 {
			t.Errorf("dust = %d, want 2", got)
		}
		if got := reloadCard(t, db, card); got.Buffs != 0 {
			t.Errorf("card buffs = %d, want 0", got.Buffs)
		}
		if n := len(eventsOfKind(t, db, p.ID, "card.buffed")); n != 0 {
			t.Errorf("%d card.buffed rows, want none", n)
		}
	})

	t.Run("stale view", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 1)

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrStale) {
			t.Fatalf("err = %v, want ErrStale", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
		if got := reloadCard(t, db, card); got.Buffs != 1 {
			t.Errorf("card buffs = %d, want 1", got.Buffs)
		}
	})

	t.Run("card not available", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 0)
		if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).
			Update(t.Context(), ant.Set(&models.Cards.Available, false)); err != nil {
			t.Fatal(err)
		}

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
	})

	t.Run("card in an open trade", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 0)
		other, _ := newBuffist(t, db, 0, 0)

		offer := &models.Trade{
			InitiatorID:  p.ID,
			ReceiverID:   other.ID,
			Status:       models.TradePending,
			ExpiresAt:    time.Now().Add(time.Hour),
			OfferCards:   []string{card.ID.String()},
			ReceiveCards: []string{},
		}
		if err := db.Trades.Insert(t.Context(), offer); err != nil {
			t.Fatal(err)
		}

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
	})

	t.Run("card owned by someone else", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 0)
		other, _ := newBuffist(t, db, 0, 0)
		if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).
			Update(t.Context(), ant.Set(&models.Cards.PlayerID, other.ID)); err != nil {
			t.Fatal(err)
		}

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
	})

	t.Run("card gone", func(t *testing.T) {
		db := testDB(t)
		p, card := newBuffist(t, db, 10, 0)
		if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).Delete(t.Context()); err != nil {
			t.Fatal(err)
		}

		if _, err := Apply(t.Context(), db, p.ID, card.ID, 0); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := dustOf(t, db, p.ID); got != 10 {
			t.Errorf("dust = %d, want 10", got)
		}
	})
}

// TestApplyDoublePress: two concurrent applies that both saw the same buff
// count resolve into exactly one buff and one spend.
func TestApplyDoublePress(t *testing.T) {
	db := testDB(t)
	p, card := newBuffist(t, db, 10, 0)

	const presses = 2
	errs := make([]error, presses)
	var wg sync.WaitGroup
	for i := range presses {
		wg.Go(func() {
			errs[i] = func() error {
				_, err := Apply(t.Context(), db, p.ID, card.ID, 0)
				return err
			}()
		})
	}
	wg.Wait()

	ok, stale := 0, 0
	for i := range presses {
		switch {
		case errs[i] == nil:
			ok++
		case errors.Is(errs[i], ErrStale):
			stale++
		default:
			t.Fatalf("unexpected error: %v", errs[i])
		}
	}
	if ok != 1 || stale != 1 {
		t.Fatalf("%d applies succeeded, %d refused; want 1 and 1", ok, stale)
	}

	if got := reloadCard(t, db, card); got.Buffs != 1 {
		t.Errorf("card buffs = %d, want 1 (buffed once)", got.Buffs)
	}
	if got := dustOf(t, db, p.ID); got != 7 {
		t.Errorf("dust = %d, want 7 (spent once)", got)
	}
	if n := len(eventsOfKind(t, db, p.ID, "card.buffed")); n != 1 {
		t.Errorf("%d card.buffed rows, want 1", n)
	}
	if n := len(eventsOfKind(t, db, p.ID, "dust.change")); n != 1 {
		t.Errorf("%d dust.change rows, want 1", n)
	}
}
