package duels

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// How long a challenge waits for an answer, the first turn waits for both
// moves and every later turn does.
const (
	ChallengeTimeout = 5 * time.Minute
	FirstTurnTimeout = 2 * time.Minute
	TurnTimeout      = 30 * time.Second
)

// Renderer refreshes a duel's public message after a change. The command
// package provides it, so this package never imports Discord handlers.
type Renderer interface {
	// UpdateMessage redraws the duel's message from the row: the fight
	// state for an active duel, the outcome for a finished one. events are
	// the last turn's engine events; notes are extra lines such as the
	// rewards summary.
	UpdateMessage(ctx context.Context, d *models.Duel, events []duel.Event, notes []string)
}

// Deps is what the duel engine reads: the duel rows and the reward
// bookkeeping from the database, the job client the timeout jobs and the
// level up notifications queue on, the compiled card library the fights run
// on, and Discord to redraw the duel's public message.
type Deps struct {
	// Rand rolls the XP rewards; NewEngine refuses a nil one.
	Rand    lootkit.Source
	DB      *models.DB
	Jobs    *jobs.Client
	DuelLib *duel.Library
	Discord Discord
}

// Discord updates a duel's public message. The bot's REST client is one.
type Discord interface {
	UpdateMessage(channelID snowflake.ID, messageID snowflake.ID, message discord.MessageUpdate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// Engine carries the shared duel services: the fight cache and the deps.
// The command handlers and the timeout workers call the same code paths, so
// a click and a deadline behave identically.
type Engine struct {
	deps     Deps
	cache    *FightCache
	renderer Renderer
	payouts  Payouts
}

// PayoutOf is what a duel that just ended paid a side.
func (e *Engine) PayoutOf(duelID uuid.UUID, side int) Payout { return e.payouts.Of(duelID, side) }

// NewEngine builds the engine over the deps' card library. Call
// RegisterWorkers once with it.
func NewEngine(d Deps) (*Engine, error) {
	if d.DuelLib == nil {
		return nil, errors.New("duels: no card library in deps")
	}
	if d.Rand == nil {
		return nil, errors.New("duels: no random source in deps")
	}
	return &Engine{deps: d, cache: NewFightCache(d.DuelLib)}, nil
}

// SetRenderer attaches the public-message renderer.
func (e *Engine) SetRenderer(r Renderer) { e.renderer = r }

func (e *Engine) log() *slog.Logger { return slog.Default() }

// ScheduleExpire queues the job that expires a still-pending challenge.
func (e *Engine) ScheduleExpire(ctx context.Context, d *models.Duel) {
	_, err := e.deps.Jobs.Insert(ctx, ExpireArgs{DuelID: d.ID}, jobs.UniqueAt(time.Now().Add(ChallengeTimeout)))
	if err != nil {
		e.log().Error("could not schedule duel expiry", "err", err, "duel_id", d.ID)
	}
}

// ScheduleTurn queues the job that applies a missed turn deadline, unique
// per duel and turn.
func (e *Engine) ScheduleTurn(ctx context.Context, d *models.Duel, turn int, at time.Time) {
	_, err := e.deps.Jobs.Insert(ctx, TurnTimeoutArgs{DuelID: d.ID, Turn: turn}, jobs.UniqueAt(at))
	if err != nil {
		e.log().Error("could not schedule duel turn timeout", "err", err, "duel_id", d.ID, "turn", turn)
	}
}

// NewSeed is a random uint64, stored as a positive bigint.
func NewSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Crypto randomness failing should not stop a duel.
		return time.Now().UnixNano()
	}
	return int64(binary.LittleEndian.Uint64(b[:]) &^ (1 << 63))
}

// CreateChallenge opens a pending duel: neither player may already be in
// one. The challenger's card is fixed by its id, the opponent's when they
// accept.
func (e *Engine) CreateChallenge(ctx context.Context, challenger, opponent *models.Player) (*models.Duel, error) {
	var created *models.Duel
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		open, err := openDuelInTx(ctx, tx, challenger.ID)
		if err != nil {
			return err
		}
		if open != nil {
			return ErrNotOpen
		}
		open, err = openDuelInTx(ctx, tx, opponent.ID)
		if err != nil {
			return err
		}
		if open != nil {
			return ErrNotOpen
		}

		cardID := challenger.SelectedCard.ID
		d := &models.Duel{
			ChallengerID:     challenger.ID,
			OpponentID:       opponent.ID,
			ChallengerCardID: &cardID,
			Status:           models.DuelPending,
		}
		if err := tx.Duels.Insert(ctx, d); err != nil {
			return err
		}
		created = d
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// openDuelInTx finds a player's pending or active duel, nil when they have
// none.
func openDuelInTx(ctx context.Context, tx *models.DB, playerID string) (*models.Duel, error) {
	for _, side := range []struct {
		status models.DuelStatus
		chall  bool
	}{
		{models.DuelPending, true},
		{models.DuelActive, true},
		{models.DuelPending, false},
		{models.DuelActive, false},
	} {
		field := &models.Duels.OpponentID
		if side.chall {
			field = &models.Duels.ChallengerID
		}
		d, err := tx.Duels.
			Where(ant.Eq(&models.Duels.Status, side.status), ant.Eq(field, playerID)).
			First(ctx)
		if err == nil {
			return d, nil
		}
		if !models.IsNotFound(err) {
			return nil, err
		}
	}
	return nil, nil
}

// OpenDuel finds a player's pending or active duel, nil when they have none.
func (e *Engine) OpenDuel(ctx context.Context, playerID string) (*models.Duel, error) {
	return openDuelInTx(ctx, e.deps.DB, playerID)
}

// SetMessage records the public message a duel lives in.
func (e *Engine) SetMessage(ctx context.Context, duelID uuid.UUID, channelID, messageID string) error {
	_, err := e.deps.DB.Duels.
		Where(ant.Eq(&models.Duels.ID, duelID)).
		Update(ctx,
			ant.Set(&models.Duels.ChannelID, channelID),
			ant.Set(&models.Duels.MessageID, messageID),
		)
	return err
}

// Fight builds the duel's fight as its row has it, for the caller alone to
// read.
func (e *Engine) Fight(d *models.Duel) (*duel.Fight, error) {
	return BuildFight(e.deps.DuelLib, d.Fighters.V, d.Seed, d.Choices.V)
}

// loadDuelTx loads and locks a duel's row inside tx.
func loadDuelTx(ctx context.Context, tx *models.DB, duelID uuid.UUID) (*models.Duel, error) {
	return tx.Duels.
		Where(ant.Eq(&models.Duels.ID, duelID)).
		ForUpdate().
		Single(ctx)
}

// sideOf reports which side a player fights on, or -1.
func sideOf(d *models.Duel, userID string) Side {
	switch userID {
	case d.ChallengerID:
		return SideChallenger
	case d.OpponentID:
		return SideOpponent
	}
	return -1
}

// selectedCardTx is a player's selected card, loaded inside a transaction.
func selectedCardTx(ctx context.Context, tx *models.DB, playerID string) (*models.Card, error) {
	p, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		IncludeOne(&models.Players.SelectedCard).
		Single(ctx)
	if err != nil {
		return nil, err
	}
	if p.SelectedCard == nil {
		return nil, errors.New("duels: the player has no selected card")
	}
	return p.SelectedCard, nil
}

// snapshot builds a fighter snapshot from a card. The Value is the
// effective one: IV plus trained EV.
func snapshot(c *models.Card) models.DuelFighter {
	return models.DuelFighter{
		CardType: c.CardType,
		Level:    c.Level,
		IV:       c.EffectiveIV(),
		Rarity:   c.Rarity,
		Buffs:    c.Buffs,
	}
}

// cardDef is a card type's definition, or an error naming it.
func cardDef(cardType string) (*cards.Card, error) {
	def := cards.Cards[cardType]
	if def == nil {
		return nil, fmt.Errorf("duels: card %q no longer exists", cardType)
	}
	return def, nil
}

// Accept snapshots both fighters, rolls the seed and opens the fight. Only
// the challenged player may accept, and only while the challenge is pending.
func (e *Engine) Accept(ctx context.Context, duelID uuid.UUID, userID string) (*models.Duel, error) {
	var accepted *models.Duel
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			return err
		}
		if userID != d.OpponentID {
			return ErrWrongPlayer
		}

		state, err := FromDuel(d).Accept()
		if err != nil {
			return err
		}

		challengerCard, err := tx.Cards.Find(ctx, *d.ChallengerCardID)
		if err != nil {
			return fmt.Errorf("duels: the challenger's card is gone: %w", err)
		}
		opponentCard, err := selectedCardTx(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("duels: select a card with /select first")
		}

		if _, err := cardDef(challengerCard.CardType); err != nil {
			return err
		}
		if _, err := cardDef(opponentCard.CardType); err != nil {
			return err
		}

		d.Fighters.V = []models.DuelFighter{snapshot(challengerCard), snapshot(opponentCard)}
		d.Seed = NewSeed()
		d.ChallengerCardID = &challengerCard.ID
		d.OpponentCardID = &opponentCard.ID
		d.TurnDeadline = time.Now().Add(FirstTurnTimeout)
		state.Apply(d)

		if err := saveDuel(ctx, tx, d); err != nil {
			return err
		}
		accepted = d
		return nil
	})
	if err != nil {
		return nil, err
	}

	e.update(ctx, accepted, nil, nil)
	e.ScheduleTurn(ctx, accepted, 1, accepted.TurnDeadline)

	return accepted, nil
}

// Decline turns a pending challenge down. Only the challenged player may.
func (e *Engine) Decline(ctx context.Context, duelID uuid.UUID, userID string) (*models.Duel, error) {
	var declined *models.Duel
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			return err
		}
		if userID != d.OpponentID {
			return ErrWrongPlayer
		}

		state, err := FromDuel(d).Decline()
		if err != nil {
			return err
		}
		state.Apply(d)

		if err := saveDuel(ctx, tx, d); err != nil {
			return err
		}
		declined = d
		return nil
	})
	if err != nil {
		return nil, err
	}

	e.update(ctx, declined, nil, []string{"The challenge was declined."})
	return declined, nil
}

// Forfeit ends an active duel: the other side wins and the rewards are
// granted like a knockout.
func (e *Engine) Forfeit(ctx context.Context, duelID uuid.UUID, userID string) (*models.Duel, []string, error) {
	var (
		forfeited *models.Duel
		notes     []string
		levels    levelUps
	)
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			return err
		}
		side := sideOf(d, userID)
		if side < 0 {
			return ErrWrongPlayer
		}
		state := FromDuel(d)
		if state.Status != models.DuelActive {
			return errors.New("duels: you have no duel to forfeit")
		}

		state = state.Forfeit(side)
		state.Apply(d)

		if len(d.Choices.V) < minTurnsForQuitRewards {
			notes = []string{quitTooEarlyNote}
			e.payouts.Put(d.ID, bothNoted(quitTooEarlyNote))
		} else {
			rewards, granted, err := grantRewardsTx(ctx, tx, e.deps.Rand, d, Side(1-side), true)
			if err != nil {
				return err
			}
			notes = rewards.Lines()
			levels = granted
			e.payouts.Put(d.ID, rewards.payouts(Side(1-side)))
		}

		if err := saveDuel(ctx, tx, d); err != nil {
			return err
		}
		forfeited = d
		return nil
	})
	e.cache.Forget(duelID) // the duel is over, or the transaction failed
	if err != nil {
		return nil, nil, err
	}

	e.update(ctx, forfeited, nil, notes)
	dispatchLevelUps(e.deps.Jobs, levels)
	return forfeited, notes, nil
}

// PickOutcome is what a choice click did.
type PickOutcome struct {
	Duel        *models.Duel
	Choice      string // as the player picked it
	ChoiceLabel string // display name for the confirmation
	Resolved    bool   // the turn resolved with this click
	Finished    bool
}

// Pick records one fighter's move for the current turn. When both moves are
// in, the turn resolves in the same transaction, under the row lock, so two
// simultaneous clicks cannot both resolve it.
func (e *Engine) Pick(ctx context.Context, duelID uuid.UUID, userID, choice string) (PickOutcome, error) {
	var (
		out    PickOutcome
		notes  []string
		events []duel.Event
		levels levelUps
	)
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			return err
		}
		side := sideOf(d, userID)
		if side < 0 {
			return ErrWrongPlayer
		}

		state := FromDuel(d)
		if state.Status != models.DuelActive {
			return errors.New("duels: the duel is over")
		}
		if state.Pending[side] != nil {
			return errors.New("duels: you already locked in a move for this turn")
		}

		fight, err := e.cache.Get(d.ID, d.Fighters.V, d.Seed, d.Choices.V)
		if err != nil {
			// A fighter snapshot names a card that is gone, or the replay
			// broke: the duel ends as a draw, no rewards.
			if err := e.endDrawTx(ctx, tx, d, &notes, err); err != nil {
				return err
			}
			out.Duel = d
			out.Resolved = true
			out.Finished = true
			return nil
		}

		parsed := ParseChoice(choice)
		if !Legal(fight, duel.Side(side), parsed) {
			return errors.New("duels: that move is no longer available")
		}

		if state, err = state.RecordChoice(side, choice); err != nil {
			return err
		}
		out.Choice = choice
		if def, err := cardDef(d.Fighters.V[side].CardType); err == nil {
			out.ChoiceLabel = choiceLabel(def, parsed)
		} else {
			out.ChoiceLabel = choice
		}

		if state.Pending[0] == nil || state.Pending[1] == nil {
			// The turn is not complete yet.
			state.Apply(d)
			if err := saveDuel(ctx, tx, d); err != nil {
				return err
			}
			out.Duel = d
			return nil
		}

		// Both moves are in: resolve the turn.
		events, notes, levels, err = e.resolveLockedTx(ctx, tx, d, fight, state)
		if err != nil {
			return err
		}
		out.Resolved = true
		out.Finished = FromDuel(d).Finished
		out.Duel = d
		return nil
	})
	if err != nil || out.Finished {
		// A failed transaction may have advanced the cached fight past the
		// stored state; a finished one is never needed again.
		e.cache.Forget(duelID)
	}
	if err != nil {
		return out, err
	}

	if out.Resolved {
		e.update(ctx, out.Duel, events, notes)
		dispatchLevelUps(e.deps.Jobs, levels)
		if !out.Finished {
			turn := len(out.Duel.Choices.V) + 1
			e.ScheduleTurn(ctx, out.Duel, turn, out.Duel.TurnDeadline)
		}
	}
	return out, nil
}

// update refreshes the public message when a renderer is attached.
func (e *Engine) update(ctx context.Context, d *models.Duel, events []duel.Event, notes []string) {
	if e.renderer == nil {
		return
	}
	e.renderer.UpdateMessage(ctx, d, events, notes)
}

// Refresh redraws the duel's public message from its row, when a renderer is
// attached.
func (e *Engine) Refresh(ctx context.Context, d *models.Duel) { e.update(ctx, d, nil, nil) }

// resolveLockedTx plays the locked pair through the engine, stores it and,
// when the fight ended, finishes the duel and grants the rewards. The
// level-ups are returned for the notifications queued after the commit.
func (e *Engine) resolveLockedTx(ctx context.Context, tx *models.DB, d *models.Duel, fight *duel.Fight, state State) ([]duel.Event, []string, levelUps, error) {
	turnEvents, err := fight.Resolve(ParseChoice(*state.Pending[0]), ParseChoice(*state.Pending[1]))
	if err != nil {
		// The choices were validated a moment ago, so an error here means a
		// script blew up the fight, which the engine ends itself.
		if _, over := fight.Result(); !over {
			return nil, nil, levelUps{}, fmt.Errorf("duels: resolve turn: %w", err)
		}
	}

	state = state.ResolveTurn()
	events := turnEvents

	var notes []string
	var levels levelUps
	if result, over := fight.Result(); over {
		state = e.finishState(state, result)
		state.Apply(d)

		if result.Reason != duel.EndScriptError && result.Winner >= 0 {
			rewards, granted, err := grantRewardsTx(ctx, tx, e.deps.Rand, d, Side(result.Winner), false)
			if err != nil {
				return nil, nil, levelUps{}, err
			}
			notes = rewards.Lines()
			levels = granted
			e.payouts.Put(d.ID, rewards.payouts(Side(result.Winner)))
		}
	} else {
		d.TurnDeadline = time.Now().Add(TurnTimeout)
		state.Apply(d)
	}

	if err := saveDuel(ctx, tx, d); err != nil {
		return nil, nil, levelUps{}, err
	}
	return events, notes, levels, nil
}

// finishState reads the engine result into the state machine's outcome.
func (e *Engine) finishState(state State, result duel.Result) State {
	switch result.Reason {
	case duel.EndKnockout:
		return state.Finish(result.Winner, models.DuelEndKnockout)
	case duel.EndTurnCap:
		return state.Finish(result.Winner, models.DuelEndTurnCap)
	case duel.EndScriptError:
		// A script blew up the fight: a draw, no rewards.
		return state.Draw(models.DuelEndScriptError)
	}
	return state.Finish(result.Winner, models.DuelEndKnockout)
}

// endDrawTx ends an active duel as a draw with reason script_error and no
// rewards: a fighter snapshot names a card that no longer exists, or the
// replay broke.
func (e *Engine) endDrawTx(ctx context.Context, tx *models.DB, d *models.Duel, notes *[]string, cause error) error {
	state := FromDuel(d).Draw(models.DuelEndScriptError)
	state.Apply(d)
	e.payouts.Put(d.ID, bothNoted(BrokenNote))

	if err := saveDuel(ctx, tx, d); err != nil {
		return err
	}
	e.log().Warn("duel ended as a draw", "err", cause, "duel_id", d.ID)
	if notes != nil {
		*notes = append(*notes, BrokenNote)
	}
	return nil
}

// ExpirePending is the challenge timeout: a still-pending duel expires and
// its message says so. Anything else is a no-op.
func (e *Engine) ExpirePending(ctx context.Context, duelID uuid.UUID) error {
	var expired *models.Duel
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			if models.IsNotFound(err) {
				return nil
			}
			return err
		}

		state, err := FromDuel(d).Expire()
		if err != nil {
			return err
		}
		if state.Status != models.DuelExpired {
			return nil // accepted meanwhile
		}
		state.Apply(d)

		if err := saveDuel(ctx, tx, d); err != nil {
			return err
		}
		expired = d
		return nil
	})
	if err != nil {
		return err
	}

	if expired != nil {
		e.update(ctx, expired, nil, []string{"The challenge expired."})
	}
	return nil
}

// TurnTimeout is the turn deadline: sides that have not picked get their
// first legal move, consecutive misses forfeit, and the turn resolves like a
// normal pair when the duel continues.
func (e *Engine) TurnTimeout(ctx context.Context, duelID uuid.UUID, turn int) error {
	var (
		updated  *models.Duel
		events   []duel.Event
		notes    []string
		levels   levelUps
		finished bool
	)
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		d, err := loadDuelTx(ctx, tx, duelID)
		if err != nil {
			if models.IsNotFound(err) {
				return nil
			}
			return err
		}

		state := FromDuel(d)
		if state.Status != models.DuelActive || state.Turn() != turn {
			return nil // the turn resolved in time, or the duel moved on
		}

		fight, err := e.cache.Get(d.ID, d.Fighters.V, d.Seed, d.Choices.V)
		if err != nil {
			if err := e.endDrawTx(ctx, tx, d, &notes, err); err != nil {
				return err
			}
			updated, finished = d, true
			return nil
		}

		fallback := fallbackChoices(fight)
		state = state.TimeoutTurn(fallback)
		state.Apply(d)

		if state.Finished {
			// Forfeit by missing twice; no turn is played.
			if state.Winner < 0 {
				notes = append(notes, "Both fighters missed too many turns: the duel is a draw.")
			} else {
				notes = append(notes, "A fighter missed too many turns and forfeited.")
				if len(d.Choices.V) < minTurnsForQuitRewards {
					notes = append(notes, quitTooEarlyNote)
					e.payouts.Put(d.ID, bothNoted(quitTooEarlyNote))
				} else {
					rewards, granted, err := grantRewardsTx(ctx, tx, e.deps.Rand, d, Side(state.Winner), true)
					if err != nil {
						return err
					}
					notes = append(notes, rewards.Lines()...)
					levels = granted
					e.payouts.Put(d.ID, rewards.payouts(Side(state.Winner)))
				}
			}
			if err := saveDuel(ctx, tx, d); err != nil {
				return err
			}
		} else {
			// The turn resolves with the pair now locked: the real picks
			// plus the defaults.
			events, notes, levels, err = e.resolveLockedTx(ctx, tx, d, fight, state)
			if err != nil {
				return err
			}
		}

		updated = d
		finished = FromDuel(d).Finished
		return nil
	})
	if err != nil || finished {
		// A failed transaction may have advanced the cached fight past the
		// stored state; a finished one is never needed again.
		e.cache.Forget(duelID)
	}
	if err != nil {
		return err
	}

	if updated == nil {
		return nil
	}
	e.update(ctx, updated, events, notes)
	dispatchLevelUps(e.deps.Jobs, levels)
	if !finished {
		next := len(updated.Choices.V) + 1
		e.ScheduleTurn(ctx, updated, next, updated.TurnDeadline)
	}
	return nil
}

// quitTooEarlyNote tells both players why a duel given up early paid
// nothing.
const quitTooEarlyNote = "No rewards: the duel was given up in its first 3 turns."

// fallbackChoices is each side's first legal choice, the move a side that
// lets its deadline pass plays.
func fallbackChoices(fight *duel.Fight) [2]string {
	var out [2]string
	for _, side := range []duel.Side{duel.SideA, duel.SideB} {
		choices := fight.Choices(side)
		if len(choices) > 0 {
			out[side] = ChoiceString(choices[0])
		}
	}
	return out
}

// saveDuel writes a duel row's mutable fields. The DB contexts the bot uses
// do not track changes, so a modified row has to be updated explicitly.
func saveDuel(ctx context.Context, tx *models.DB, d *models.Duel) error {
	_, err := tx.Duels.UpdateMany(ctx, []*models.Duel{d},
		ant.F(&models.Duels.ChallengerCardID),
		ant.F(&models.Duels.OpponentCardID),
		ant.F(&models.Duels.Fighters),
		ant.F(&models.Duels.Seed),
		ant.F(&models.Duels.Choices),
		ant.F(&models.Duels.PendingA),
		ant.F(&models.Duels.PendingB),
		ant.F(&models.Duels.MissedA),
		ant.F(&models.Duels.MissedB),
		ant.F(&models.Duels.Status),
		ant.F(&models.Duels.WinnerID),
		ant.F(&models.Duels.EndReason),
		ant.F(&models.Duels.TurnDeadline),
	)
	return err
}
