package upgrade

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testNow pins the engine clock so ExpiresAt is exact.
var testNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

// testEngine builds the engine over a disposable database:
// TEST_DATABASE_URL=postgres://... The job client queues without running,
// so the scheduled auto-bank jobs pile up harmlessly.
func testEngine(t *testing.T) (*Engine, *models.DB) {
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
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	jc, workers, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	e := NewEngine(&deps.Deps{DB: db, Jobs: jc, Workers: workers})
	RegisterWorkers(e)
	e.now = func() time.Time { return testNow }
	return e, db
}

// idSeq keeps player ids unique when two are made in the same instant.
var idSeq atomic.Int64

// newUpgrader makes a player with the given liens and an available card at
// the given centi-EV, removed again when the test ends.
func newUpgrader(t *testing.T, db *models.DB, liens int64, ev int) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// the other DB tests: whichever runs first writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(strconv.FormatInt(time.Now().UnixNano()+idSeq.Add(1), 10), "upgrade-db-test")
	p.Liens = liens
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:        p.ID,
		CardType:        "ruby",
		Available:       true,
		Level:           10,
		IndividualValue: 50,
		EffortValue:     ev,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.CardUpgradeSessions.Where(ant.Eq(&models.CardUpgradeSessions.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.InitiatorID, p.ID)).Delete(ctx)
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.ReceiverID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})
	return p, card
}

// constSource always rolls the same side: anything below 0.5 always hits
// (every chance is above its roll of 0), anything else always misses (every
// chance is below its roll of 1).
type constSource float64

func (c constSource) Int63() int64 {
	if c >= 0.5 {
		// Just under 1: a roll of exactly 1 would make Float64 resample
		// forever, while this reads as 1-2⁻⁵³ and misses every chance.
		return math.MaxInt64 - 1023
	}
	return 0
}

func (c constSource) Seed(int64) {}

func rngRolling(v float64) func() *rand.Rand {
	return func() *rand.Rand { return rand.New(constSource(v)) }
}

// openSessions counts the player's open upgrade sessions.
func openSessions(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()
	n, err := db.CardUpgradeSessions.Where(
		ant.Eq(&models.CardUpgradeSessions.PlayerID, playerID),
		ant.Eq(&models.CardUpgradeSessions.Status, models.UpgradeOpen),
	).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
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

// reloadSession reads the session back from the database.
func reloadSession(t *testing.T, db *models.DB, s *models.CardUpgradeSession) *models.CardUpgradeSession {
	t.Helper()
	got, err := db.CardUpgradeSessions.Find(t.Context(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// liensOf reads a player's balance back from the database.
func liensOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()
	p, err := db.Players.Find(t.Context(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

// TestStartTakesFeeAndOpensSession: starting takes the entry fee and opens
// one session armed for the idle timeout.
func TestStartTakesFeeAndOpensSession(t *testing.T) {
	e, db := testEngine(t)
	p, card := newUpgrader(t, db, 10000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != models.UpgradeOpen {
		t.Errorf("status = %q, want open", s.Status)
	}
	if s.StartEV != 0 || s.Unbanked != 0 || s.Pushes != 0 {
		t.Errorf("session state = %+v, want a fresh one", s)
	}
	if s.Fee != Fee(0) {
		t.Errorf("fee = %d, want %d", s.Fee, Fee(0))
	}
	if want := testNow.Add(IdleTimeout); !s.ExpiresAt.Equal(want) {
		t.Errorf("expires at %v, want %v", s.ExpiresAt, want)
	}

	if got := liensOf(t, db, p.ID); got != 10000-Fee(0) {
		t.Errorf("liens = %d, want %d", got, 10000-Fee(0))
	}
	if got := openSessions(t, db, p.ID); got != 1 {
		t.Errorf("%d open sessions, want 1", got)
	}
}

// TestStartRefusals: every refusal leaves the balance and the session table
// untouched.
func TestStartRefusals(t *testing.T) {
	t.Run("not enough liens", func(t *testing.T) {
		e, db := testEngine(t)
		p, card := newUpgrader(t, db, 4999, 0)

		if _, err := e.Start(t.Context(), p.ID, card.ID); !errors.Is(err, ErrNotEnoughLiens) {
			t.Fatalf("err = %v, want ErrNotEnoughLiens", err)
		}
		if got := liensOf(t, db, p.ID); got != 4999 {
			t.Errorf("liens = %d, want 4999", got)
		}
		if got := openSessions(t, db, p.ID); got != 0 {
			t.Errorf("%d open sessions, want none", got)
		}
	})

	t.Run("card maxed", func(t *testing.T) {
		e, db := testEngine(t)
		p, card := newUpgrader(t, db, 100000, EVCap)

		if _, err := e.Start(t.Context(), p.ID, card.ID); !errors.Is(err, ErrCardMaxed) {
			t.Fatalf("err = %v, want ErrCardMaxed", err)
		}
		if got := liensOf(t, db, p.ID); got != 100000 {
			t.Errorf("liens = %d, want 100000", got)
		}
		if got := openSessions(t, db, p.ID); got != 0 {
			t.Errorf("%d open sessions, want none", got)
		}
	})

	t.Run("card not available", func(t *testing.T) {
		e, db := testEngine(t)
		p, card := newUpgrader(t, db, 100000, 0)
		if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).
			Update(t.Context(), ant.Set(&models.Cards.Available, false)); err != nil {
			t.Fatal(err)
		}

		if _, err := e.Start(t.Context(), p.ID, card.ID); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := liensOf(t, db, p.ID); got != 100000 {
			t.Errorf("liens = %d, want 100000", got)
		}
		if got := openSessions(t, db, p.ID); got != 0 {
			t.Errorf("%d open sessions, want none", got)
		}
	})

	t.Run("card in an open trade", func(t *testing.T) {
		e, db := testEngine(t)
		p, card := newUpgrader(t, db, 100000, 0)
		other, _ := newUpgrader(t, db, 0, 0)

		offered := &models.Trade{
			InitiatorID:  p.ID,
			ReceiverID:   other.ID,
			Status:       models.TradePending,
			ExpiresAt:    testNow.Add(time.Hour),
			OfferCards:   []string{card.ID.String()},
			ReceiveCards: []string{},
		}
		if err := db.Trades.Insert(t.Context(), offered); err != nil {
			t.Fatal(err)
		}

		if _, err := e.Start(t.Context(), p.ID, card.ID); !errors.Is(err, ErrCardUnavailable) {
			t.Fatalf("err = %v, want ErrCardUnavailable", err)
		}
		if got := liensOf(t, db, p.ID); got != 100000 {
			t.Errorf("liens = %d, want 100000", got)
		}
		if got := openSessions(t, db, p.ID); got != 0 {
			t.Errorf("%d open sessions, want none", got)
		}
	})

	t.Run("session already open", func(t *testing.T) {
		e, db := testEngine(t)
		p, card := newUpgrader(t, db, 20000, 0)

		if _, err := e.Start(t.Context(), p.ID, card.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Start(t.Context(), p.ID, card.ID); !errors.Is(err, ErrSessionOpen) {
			t.Fatalf("err = %v, want ErrSessionOpen", err)
		}
		if got := liensOf(t, db, p.ID); got != 20000-Fee(0) {
			t.Errorf("liens = %d, want %d (one fee only)", got, 20000-Fee(0))
		}
		if got := openSessions(t, db, p.ID); got != 1 {
			t.Errorf("%d open sessions, want 1", got)
		}
	})
}

// TestPushHitThenBank: two hits bank the rolled pile once the player banks.
// With the constant roll the gains are 50 then 49 centi.
func TestPushHitThenBank(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}

	out, err := e.Push(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Step != StepHit || out.Session.Unbanked != 50 || out.Gained != 50 || out.Big {
		t.Fatalf("first push = %+v (%v), want a hit of 50 centi at unbanked 50", out, out.Step)
	}

	out, err = e.Push(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Step != StepHit || out.Session.Unbanked != 99 || out.Gained != 49 {
		t.Fatalf("second push = %+v (%v), want a hit of 49 centi at unbanked 99", out, out.Step)
	}

	out, err = e.Bank(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Banked != 99 {
		t.Errorf("banked = %d, want 99", out.Banked)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 99 {
		t.Errorf("card EV = %d, want 99", got.EffortValue)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
}

// TestMissKeepsStartEV: a miss loses the unbanked pile and leaves the card
// where it started.
func TestMissKeepsStartEV(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 400)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}

	if out, err := e.Push(t.Context(), p.ID, s.ID); err != nil || out.Step != StepHit || out.Gained != 40 {
		t.Fatalf("first push = %v, %v; want a hit of 40 centi", out, err)
	}

	e.rng = rngRolling(1)
	out, err := e.Push(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Step != StepMiss {
		t.Fatalf("step = %v, want StepMiss", out.Step)
	}
	if out.Banked != 0 {
		t.Errorf("banked = %d, want 0", out.Banked)
	}
	if out.Lost != 40 {
		t.Errorf("lost = %d, want 40 (the pile before the miss)", out.Lost)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 400 {
		t.Errorf("card EV = %d, want 400", got.EffortValue)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeMissed || got.Unbanked != 0 {
		t.Errorf("session = %+v, want missed with an empty pile", got)
	}
}

// TestCapAutoBanks: a hit that reaches EVCap banks by itself.
func TestCapAutoBanks(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 200000, EVCap-1)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}

	out, err := e.Push(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Step != StepCapped {
		t.Fatalf("step = %v, want StepCapped", out.Step)
	}
	if out.Banked != 1 {
		t.Errorf("banked = %d, want 1 (one centi of room)", out.Banked)
	}
	if got := reloadCard(t, db, card); got.EffortValue != EVCap {
		t.Errorf("card EV = %d, want %d", got.EffortValue, EVCap)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
}

// TestWrongPlayer: nobody else can press a session's buttons.
func TestWrongPlayer(t *testing.T) {
	e, db := testEngine(t)
	p, card := newUpgrader(t, db, 100000, 0)
	other, _ := newUpgrader(t, db, 0, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.Push(t.Context(), other.ID, s.ID); !errors.Is(err, ErrWrongPlayer) {
		t.Fatalf("push err = %v, want ErrWrongPlayer", err)
	}
	if _, err := e.Bank(t.Context(), other.ID, s.ID); !errors.Is(err, ErrWrongPlayer) {
		t.Fatalf("bank err = %v, want ErrWrongPlayer", err)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeOpen || got.Unbanked != 0 {
		t.Errorf("session = %+v, want untouched and open", got)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 0 {
		t.Errorf("card EV = %d, want 0", got.EffortValue)
	}
}

// TestDoubleBank: two concurrent banks apply the pile once, exactly one of
// them succeeds.
func TestDoubleBank(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Push(t.Context(), p.ID, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Push(t.Context(), p.ID, s.ID); err != nil {
		t.Fatal(err)
	}

	const banks = 2
	outs := make([]*Outcome, banks)
	errs := make([]error, banks)
	var wg sync.WaitGroup
	for i := range banks {
		wg.Go(func() {
			outs[i], errs[i] = e.Bank(t.Context(), p.ID, s.ID)
		})
	}
	wg.Wait()

	ok, closed := 0, 0
	for i := range banks {
		switch {
		case errs[i] == nil:
			ok++
		case errors.Is(errs[i], ErrSessionClosed):
			closed++
		default:
			t.Fatalf("unexpected error: %v", errs[i])
		}
	}
	if ok != 1 || closed != 1 {
		t.Fatalf("%d banks succeeded, %d refused; want 1 and 1", ok, closed)
	}
	if banked := outs[0]; errs[0] == nil && banked.Banked != 99 {
		t.Errorf("banked = %d, want 99", banked.Banked)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 99 {
		t.Errorf("card EV = %d, want 99 (banked once)", got.EffortValue)
	}
}

// TestBankAfterCardMoved: a card that changed owner mid-session banks
// nothing on anyone.
func TestBankAfterCardMoved(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)
	other, _ := newUpgrader(t, db, 0, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Push(t.Context(), p.ID, s.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).
		Update(t.Context(), ant.Set(&models.Cards.PlayerID, other.ID)); err != nil {
		t.Fatal(err)
	}

	out, err := e.Bank(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Card != nil {
		t.Errorf("outcome card = %+v, want nil", out.Card)
	}
	if out.Banked != 0 {
		t.Errorf("banked = %d, want 0", out.Banked)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 0 {
		t.Errorf("card EV = %d, want 0", got.EffortValue)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
}

// TestPushAfterIdle: a push on a session that sat past its deadline banks
// the pile without rolling.
func TestPushAfterIdle(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := e.Push(t.Context(), p.ID, s.ID); err != nil || out.Step != StepHit {
		t.Fatalf("first push = %v, %v; want a hit", out, err)
	}

	e.now = func() time.Time { return testNow.Add(IdleTimeout).Add(time.Minute) }
	rolled := false
	e.rng = func() *rand.Rand { rolled = true; return rand.New(constSource(0)) }

	out, err := e.Push(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Expired {
		t.Error("push after the idle timeout did not report Expired")
	}
	if out.Banked != 50 {
		t.Errorf("banked = %d, want 50", out.Banked)
	}
	if rolled {
		t.Error("push after the idle timeout rolled the dice")
	}
	if got := reloadCard(t, db, card); got.EffortValue != 50 {
		t.Errorf("card EV = %d, want 50", got.EffortValue)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
}

// TestExpireNoopWhenActive: the auto-bank job only acts on a session that is
// both open and past its deadline.
func TestExpireNoopWhenActive(t *testing.T) {
	e, db := testEngine(t)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}

	retryIn, err := e.Expire(t.Context(), s.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if retryIn <= 0 || retryIn > IdleTimeout+time.Second {
		t.Errorf("retryIn = %v, want a wait until the deadline", retryIn)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeOpen {
		t.Errorf("status = %q, want open", got.Status)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 0 {
		t.Errorf("card EV = %d, want 0", got.EffortValue)
	}
}

// TestNoRefund: the fee stays gone when the card disappears before banking.
func TestNoRefund(t *testing.T) {
	e, db := testEngine(t)
	p, card := newUpgrader(t, db, 10000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := liensOf(t, db, p.ID); got != 10000-Fee(0) {
		t.Fatalf("liens after start = %d, want %d", got, 10000-Fee(0))
	}

	if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, card.ID)).Delete(t.Context()); err != nil {
		t.Fatal(err)
	}

	out, err := e.Bank(t.Context(), p.ID, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Card != nil {
		t.Errorf("outcome card = %+v, want nil", out.Card)
	}
	if got := liensOf(t, db, p.ID); got != 10000-Fee(0) {
		t.Errorf("liens = %d, want %d (no refund)", got, 10000-Fee(0))
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
}

// TestStaleButtons: finished sessions refuse everything, and a new Start
// pays a new fee for a new session.
func TestStaleButtons(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(1)
	p, card := newUpgrader(t, db, 30000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := e.Push(t.Context(), p.ID, s.ID); err != nil || out.Step != StepMiss {
		t.Fatalf("first push = %v, %v; want a miss", out, err)
	}

	if _, err := e.Push(t.Context(), p.ID, s.ID); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("stale push err = %v, want ErrSessionClosed", err)
	}
	if _, err := e.Bank(t.Context(), p.ID, s.ID); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("stale bank err = %v, want ErrSessionClosed", err)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 0 {
		t.Errorf("card EV = %d, want 0", got.EffortValue)
	}
	if got := liensOf(t, db, p.ID); got != 30000-Fee(0) {
		t.Errorf("liens = %d, want %d", got, 30000-Fee(0))
	}

	again, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == s.ID {
		t.Errorf("second start reused session id %s", s.ID)
	}
	if again.Status != models.UpgradeOpen {
		t.Errorf("second session status = %q, want open", again.Status)
	}
	if got := liensOf(t, db, p.ID); got != 30000-2*Fee(0) {
		t.Errorf("liens = %d, want %d (two fees)", got, 30000-2*Fee(0))
	}
	if got := openSessions(t, db, p.ID); got != 1 {
		t.Errorf("%d open sessions, want 1", got)
	}
}

// TestDefaultRNGIsUnseeded: two engines never roll the same first value, so
// nobody can replay a roll from a fixed or truncated seed.
func TestDefaultRNGIsUnseeded(t *testing.T) {
	e1, _ := testEngine(t)
	e2, _ := testEngine(t)

	a := e1.rng().Float64()
	b := e2.rng().Float64()
	if a == b {
		t.Fatalf("two engines rolled the same first value %v", a)
	}
	if a < 0 || a >= 1 || b < 0 || b >= 1 {
		t.Fatalf("rolls out of range: %v, %v", a, b)
	}
}

// TestExpireBanksPastDeadline: the job banks an open session once its
// deadline has passed, and a job from before a later push does nothing.
func TestExpireBanksPastDeadline(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Push(t.Context(), p.ID, s.ID); err != nil {
		t.Fatal(err)
	}

	e.now = func() time.Time { return testNow.Add(IdleTimeout).Add(time.Minute) }
	// The job scheduled at start (0 pushes) is stale after the push.
	if retryIn, err := e.Expire(t.Context(), s.ID, 0); err != nil || retryIn != 0 {
		t.Fatalf("stale job = %v, %v; want dropped", retryIn, err)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeOpen {
		t.Fatalf("stale job changed the session: %q", got.Status)
	}
	if _, err := e.Expire(t.Context(), s.ID, 1); err != nil {
		t.Fatal(err)
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("status = %q, want banked", got.Status)
	}
	if got := reloadCard(t, db, card); got.EffortValue != 50 {
		t.Errorf("card EV = %d, want 50", got.EffortValue)
	}
}

// TestStartBanksStaleSession: an open session past its deadline (its job
// lost) never locks the player out: the next Start banks it and opens a new
// one.
func TestStartBanksStaleSession(t *testing.T) {
	e, db := testEngine(t)
	e.rng = rngRolling(0)
	p, card := newUpgrader(t, db, 100000, 0)

	s, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Push(t.Context(), p.ID, s.ID); err != nil {
		t.Fatal(err)
	}

	e.now = func() time.Time { return testNow.Add(IdleTimeout).Add(time.Minute) }
	next, err := e.Start(t.Context(), p.ID, card.ID)
	if err != nil {
		t.Fatalf("start after a stale session = %v, want a new session", err)
	}
	if next.ID == s.ID {
		t.Error("start reused the stale session")
	}
	if got := reloadSession(t, db, s); got.Status != models.UpgradeBanked {
		t.Errorf("stale session status = %q, want banked", got.Status)
	}
	if next.StartEV != 50 {
		t.Errorf("new session StartEV = %d, want 50 (the banked hit)", next.StartEV)
	}
	if got := liensOf(t, db, p.ID); got != 100000-Fee(0)-Fee(50) {
		t.Errorf("liens = %d, want both fees taken", got)
	}
}

// TestStartAtRefusesAChangedPrice: an entry screen priced at an older EV
// charges nothing once the card's EV moved.
func TestStartAtRefusesAChangedPrice(t *testing.T) {
	e, db := testEngine(t)
	p, card := newUpgrader(t, db, 100000, 300)

	if _, err := e.StartAt(t.Context(), p.ID, card.ID, 0); !errors.Is(err, ErrPriceChanged) {
		t.Fatalf("start at a stale EV = %v, want ErrPriceChanged", err)
	}
	if got := liensOf(t, db, p.ID); got != 100000 {
		t.Errorf("liens = %d, want 100000 (nothing charged)", got)
	}
	if _, err := e.StartAt(t.Context(), p.ID, card.ID, 300); err != nil {
		t.Fatalf("start at the current EV = %v", err)
	}
	if got := liensOf(t, db, p.ID); got != 100000-Fee(300) {
		t.Errorf("liens = %d, want %d", got, 100000-Fee(300))
	}
}
