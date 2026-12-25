package upgrade

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"math/rand"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
)

var (
	// ErrSessionOpen is returned when the player already has a session open.
	ErrSessionOpen = errors.New("upgrade: you already have a session open")
	// ErrWrongPlayer is returned when someone acts on a session that is not
	// theirs.
	ErrWrongPlayer = errors.New("upgrade: not your session")
	// ErrSessionClosed is returned when the session is over: banked, missed,
	// expired or never existed, so its buttons are stale.
	ErrSessionClosed = errors.New("upgrade: that session is over")
	// ErrCardUnavailable is returned when the card is not owned, not
	// available or sits in an open trade.
	ErrCardUnavailable = errors.New("upgrade: that card is unavailable")
	// ErrCardMaxed is returned when the card already carries EVCap EV.
	ErrCardMaxed = errors.New("upgrade: that card's EV is maxed")
	// ErrPriceChanged is returned when the card's EV, and so its fee, moved
	// since the entry screen showed a price.
	ErrPriceChanged = errors.New("upgrade: the price changed")
	// ErrNotEnoughLiens is returned when the player cannot pay the entry fee.
	ErrNotEnoughLiens = errors.New("upgrade: not enough liens")
)

// Outcome is what one interaction did to a session. Card is nil when the
// card is no longer the session player's, and Banked is the centi-EV
// actually added to it. All EV values are centi.
type Outcome struct {
	Session *models.CardUpgradeSession
	Card    *models.Card
	Step    Step
	Banked  int
	// Gained and Big are the roll of a hit push: the centi-EV it added to
	// the pile and whether the factor was a big one. Zero on a miss and on
	// every bank.
	Gained int
	Big    bool
	// Lost is the unbanked pile a miss destroyed, so the miss message can
	// name it.
	Lost    int
	Expired bool
}

// Deps is what the engine reads: the sessions and cards from the database,
// and the job client the auto-bank is queued on.
type Deps struct {
	DB   *models.DB
	Jobs *jobs.Client
}

// Engine runs the /upgrade minigame over the database: one open session per
// player, rows locked so double-presses and races resolve once. Rolls come
// from an unpredictable source, and tests replace rng and now.
type Engine struct {
	deps Deps
	rng  func() *rand.Rand
	now  func() time.Time
}

// NewEngine builds the engine over its dependencies. Call RegisterWorkers
// once with it so idle sessions bank themselves.
func NewEngine(d Deps) *Engine {
	return &Engine{
		deps: d,
		rng:  cryptoRNG,
		now:  time.Now,
	}
}

// SetRNG replaces where pushes roll from: the web API's handler injects a
// deterministic one in tests.
func (e *Engine) SetRNG(rng func() *rand.Rand) { e.rng = rng }

// SetNow replaces the engine's clock: tests pin it so deadlines are exact.
func (e *Engine) SetNow(now func() time.Time) { e.now = now }

// Now is the engine's clock: the Forge's refusals read the same time the
// engine's checks will.
func (e *Engine) Now() time.Time { return e.now() }

// cryptoRNG returns a fresh generator seeded from the operating system's
// randomness: nobody can predict or replay a roll. crypto/rand.Read never
// returns an error (the program aborts instead), so there is no weaker
// fallback seed to guess.
func cryptoRNG() *rand.Rand {
	var b [8]byte
	_, _ = crand.Read(b[:])
	return rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(b[:]) &^ (1 << 63))))
}

func (e *Engine) log() *slog.Logger { return slog.Default() }

// scheduleAutoBank queues the job that banks a session left idle until at,
// unique per session and push count.
func (e *Engine) scheduleAutoBank(ctx context.Context, sessionID uuid.UUID, pushes int, at time.Time) {
	_, err := e.deps.Jobs.Insert(ctx, AutoBankArgs{SessionID: sessionID, Pushes: pushes}, jobs.UniqueAt(at))
	if err != nil {
		e.log().Error("could not schedule upgrade auto-bank", "err", err, "session_id", sessionID)
	}
}

// Start takes the entry fee and opens a session on the card. The player may
// run one session at a time; the card must be theirs, available and out of
// any open trade.
func (e *Engine) Start(ctx context.Context, playerID string, cardID uuid.UUID) (*models.CardUpgradeSession, error) {
	return e.StartAt(ctx, playerID, cardID, -1)
}

// StartAt is Start for an entry screen that showed the fee of a card at
// expectedCenti centi-EV: if the card's EV moved since, nothing is charged
// and ErrPriceChanged says so, so a player never pays more than they were
// shown. A negative expectedCenti accepts any EV.
func (e *Engine) StartAt(ctx context.Context, playerID string, cardID uuid.UUID, expectedCenti int) (*models.CardUpgradeSession, error) {
	now := e.now()

	var session *models.CardUpgradeSession
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		// The player row lock serialises two concurrent starts: the second
		// one re-reads after the first commits and sees its session.
		if _, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			Single(ctx); err != nil {
			return err
		}

		open, err := tx.CardUpgradeSessions.Where(
			ant.Eq(&models.CardUpgradeSessions.PlayerID, playerID),
			ant.Eq(&models.CardUpgradeSessions.Status, models.UpgradeOpen),
		).First(ctx)
		if err != nil && !models.IsNotFound(err) {
			return err
		}
		if open != nil {
			// A session past its deadline whose auto-bank job has not run
			// (or never will) banks here, so a lost job can never lock the
			// player out of upgrading.
			if !now.After(open.ExpiresAt) {
				return ErrSessionOpen
			}
			if _, _, err := e.bankTx(ctx, tx, open); err != nil {
				return err
			}
			if err := saveSessionTx(ctx, tx, open); err != nil {
				return err
			}
		}

		card, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, cardID)).
			ForUpdate().
			Single(ctx)
		if models.IsNotFound(err) || (err == nil && (card.PlayerID != playerID || !card.Available)) {
			return ErrCardUnavailable
		}
		if err != nil {
			return err
		}

		inTrade, err := trades.CardInOpenTrade(ctx, tx, playerID, cardID, now)
		if err != nil {
			return err
		}
		if inTrade {
			return ErrCardUnavailable
		}

		if card.EffortValue >= EVCap {
			return ErrCardMaxed
		}
		if expectedCenti >= 0 && card.EffortValue != expectedCenti {
			return ErrPriceChanged
		}

		fee := Fee(card.EffortValue)
		ok, err := ledger.SpendLiens(ctx, tx, playerID, fee, ledger.SourceUpgrade)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotEnoughLiens
		}

		s := &models.CardUpgradeSession{
			PlayerID:  playerID,
			CardID:    cardID,
			StartEV:   card.EffortValue,
			Fee:       fee,
			Status:    models.UpgradeOpen,
			ExpiresAt: now.Add(IdleTimeout),
		}
		if err := tx.CardUpgradeSessions.Insert(ctx, s); err != nil {
			return err
		}
		session = s
		return nil
	})
	if err != nil {
		return nil, err
	}

	e.scheduleAutoBank(ctx, session.ID, 0, session.ExpiresAt)
	return session, nil
}

// Push rolls one push on an open session. A session left idle past its
// deadline banks by itself instead: no roll, the pile is safe.
func (e *Engine) Push(ctx context.Context, playerID string, sessionID uuid.UUID) (*Outcome, error) {
	now := e.now()

	var out *Outcome
	var hit bool
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		s, err := loadSessionTx(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		if s.PlayerID != playerID {
			return ErrWrongPlayer
		}
		if s.Status != models.UpgradeOpen {
			return ErrSessionClosed
		}

		if now.After(s.ExpiresAt) {
			// The deadline passed before the job ran: bank, don't roll.
			banked, card, err := e.bankTx(ctx, tx, s)
			if err != nil {
				return err
			}
			out = &Outcome{Session: s, Card: card, Banked: banked, Expired: true}
			return saveSessionTx(ctx, tx, s)
		}

		next, step, roll := State{StartEV: s.StartEV, Unbanked: s.Unbanked, Pushes: s.Pushes}.Push(e.rng())
		lost := s.Unbanked // the pile a miss here destroys
		s.Unbanked = next.Unbanked
		s.Pushes = next.Pushes
		hit = step == StepHit

		switch step {
		case StepMiss:
			s.Status = models.UpgradeMissed
			missed := ownedCardTx(ctx, tx, s)
			out = &Outcome{Session: s, Card: missed, Step: step, Lost: lost}
			// A miss is recorded as the upgrade attempt it ended: the EV
			// did not move, and the pushes say how far it got. A card that
			// is gone or no longer owned says nothing.
			if missed != nil {
				missID := missed.ID
				if err := ledger.Record(ctx, tx, ledger.Event{
					Kind:     ledger.KindCardUpgraded,
					Source:   ledger.SourceUpgrade,
					PlayerID: s.PlayerID,
					CardID:   &missID,
					RefID:    s.ID.String(),
					Data: map[string]any{
						"ev_before": missed.EffortValue,
						"ev_after":  missed.EffortValue,
						"pushes":    s.Pushes,
					},
				}); err != nil {
					return err
				}
			}
		case StepCapped:
			banked, card, err := e.bankTx(ctx, tx, s)
			if err != nil {
				return err
			}
			out = &Outcome{Session: s, Card: card, Step: step, Banked: banked}
		default:
			s.ExpiresAt = now.Add(IdleTimeout)
			out = &Outcome{Session: s, Card: ownedCardTx(ctx, tx, s), Step: step, Gained: roll.Gained, Big: roll.Big}
		}

		return saveSessionTx(ctx, tx, s)
	})
	if err != nil {
		return nil, err
	}

	// Every hit re-arms the idle deadline with a fresh job.
	if hit {
		e.scheduleAutoBank(ctx, sessionID, out.Session.Pushes, out.Session.ExpiresAt)
	}
	return out, nil
}

// Bank applies a session's unbanked pile to its card and closes the
// session.
func (e *Engine) Bank(ctx context.Context, playerID string, sessionID uuid.UUID) (*Outcome, error) {
	var out *Outcome
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		s, err := loadSessionTx(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		if s.PlayerID != playerID {
			return ErrWrongPlayer
		}
		if s.Status != models.UpgradeOpen {
			return ErrSessionClosed
		}

		banked, card, err := e.bankTx(ctx, tx, s)
		if err != nil {
			return err
		}
		out = &Outcome{Session: s, Card: card, Banked: banked}
		return saveSessionTx(ctx, tx, s)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Expire is the auto-bank job's entry for the job scheduled after push
// number pushes. A session still open and past its deadline banks its pile.
// When the job fires before the deadline (clock skew between the app and
// the job runner), retryIn says how long to wait before checking again, so
// the session can never stay open forever. A job made stale by a later
// push, or a closed or missing session, is dropped.
func (e *Engine) Expire(ctx context.Context, sessionID uuid.UUID, pushes int) (retryIn time.Duration, err error) {
	err = e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		s, err := tx.CardUpgradeSessions.
			Where(ant.Eq(&models.CardUpgradeSessions.ID, sessionID)).
			ForUpdate().
			Single(ctx)
		if models.IsNotFound(err) {
			return nil // the session is gone: nothing to bank
		}
		if err != nil {
			return err
		}
		if s.Status != models.UpgradeOpen || s.Pushes != pushes {
			return nil
		}
		if now := e.now(); !now.After(s.ExpiresAt) {
			retryIn = s.ExpiresAt.Sub(now) + time.Second
			return nil
		}

		if _, _, err := e.bankTx(ctx, tx, s); err != nil {
			return err
		}
		return saveSessionTx(ctx, tx, s)
	})
	return retryIn, err
}

// loadSessionTx locks a session's row. A session that does not exist is as
// closed as one that finished: stale buttons refuse either way.
func loadSessionTx(ctx context.Context, tx *models.DB, sessionID uuid.UUID) (*models.CardUpgradeSession, error) {
	s, err := tx.CardUpgradeSessions.
		Where(ant.Eq(&models.CardUpgradeSessions.ID, sessionID)).
		ForUpdate().
		Single(ctx)
	if models.IsNotFound(err) {
		return nil, ErrSessionClosed
	}
	return s, err
}

// bankTx applies a session's unbanked pile to its card and marks the
// session banked in memory; the caller saves the row. A card that is gone
// or changed owner banks nothing: the fee was taken at start and never
// comes back.
func (e *Engine) bankTx(ctx context.Context, tx *models.DB, s *models.CardUpgradeSession) (int, *models.Card, error) {
	card, err := tx.Cards.
		Where(ant.Eq(&models.Cards.ID, s.CardID)).
		ForUpdate().
		Single(ctx)

	var owned *models.Card
	banked := 0
	switch {
	case models.IsNotFound(err):
		// The card was released or deleted: nothing to add.
	case err != nil:
		return 0, nil, err
	case card.PlayerID != s.PlayerID:
		// The card was traded or sold: the new owner gets nothing.
	default:
		before := card.EffortValue
		card.EffortValue = min(EVCap, card.EffortValue+s.Unbanked)
		banked = card.EffortValue - before
		owned = card
		if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card}, ant.F(&models.Cards.EffortValue)); err != nil {
			return 0, nil, err
		}
		// The upgrade is recorded in the same transaction: the EV the
		// session started from, what it reached, and how many pushes it
		// took. The fee's money is the liens.change row Start wrote.
		cardID := card.ID
		if err := ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindCardUpgraded,
			Source:   ledger.SourceUpgrade,
			PlayerID: s.PlayerID,
			CardID:   &cardID,
			RefID:    s.ID.String(),
			Data: map[string]any{
				"ev_before": before,
				"ev_after":  card.EffortValue,
				"pushes":    s.Pushes,
			},
		}); err != nil {
			return 0, nil, err
		}
	}

	s.Status = models.UpgradeBanked
	return banked, owned, nil
}

// ownedCardTx loads the session's card read-only for an outcome's display,
// nil when it no longer belongs to the session's player.
func ownedCardTx(ctx context.Context, tx *models.DB, s *models.CardUpgradeSession) *models.Card {
	card, err := tx.Cards.
		Where(ant.Eq(&models.Cards.ID, s.CardID)).
		Single(ctx)
	if err != nil || card.PlayerID != s.PlayerID {
		return nil
	}
	return card
}

// saveSessionTx writes the session's state fields to its row.
func saveSessionTx(ctx context.Context, tx *models.DB, s *models.CardUpgradeSession) error {
	_, err := tx.CardUpgradeSessions.UpdateMany(ctx, []*models.CardUpgradeSession{s},
		ant.F(&models.CardUpgradeSessions.Unbanked),
		ant.F(&models.CardUpgradeSessions.Pushes),
		ant.F(&models.CardUpgradeSessions.Status),
		ant.F(&models.CardUpgradeSessions.ExpiresAt),
	)
	return err
}
