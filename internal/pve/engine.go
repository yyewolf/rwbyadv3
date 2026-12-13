package pve

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duel/ai"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// How long a turn waits for the player's move, and how often a player may
// receive solo fight rewards per day. Beyond it the fight is still played
// and recorded, without rewards.
const (
	TurnTimeout      = 2 * time.Minute
	MaxRewardsPerDay = 10
)

var (
	// ErrNotOpen is returned when a player already has an active fight.
	ErrNotOpen = errors.New("pve: a Grimm fight is already in progress")
	// ErrWrongPlayer is returned when someone acts on a fight that is not
	// theirs.
	ErrWrongPlayer = errors.New("pve: not your fight")
	// ErrNoSelectedCard is returned when the player has no selected card.
	ErrNoSelectedCard = errors.New("pve: select a card with /select first")
	// ErrCardUnavailable is returned when the selected card is on a mission,
	// listed or otherwise unavailable.
	ErrCardUnavailable = errors.New("pve: your selected card is not available")
)

// OnBossDamage is set by the arenas package: it adds a resolved turn's boss
// damage to the arena's shared pool inside the same transaction, and ends
// the arena when its pool is empty. Nil for solo fights.
var OnBossDamage func(ctx context.Context, tx *models.DB, f *models.PveFight, dmg int) (arenaWon bool, err error)

// Renderer refreshes a fight's public message after a change. The command
// package provides it, so this package never imports Discord handlers.
type Renderer interface {
	// UpdateMessage redraws the fight's message from the row: the fight
	// state for an active fight, the outcome for a finished one. events are
	// the last turn's engine events; notes are extra lines such as the
	// rewards summary.
	UpdateMessage(ctx context.Context, f *models.PveFight, events []duel.Event, notes []string)
}

// PickOutcome is what a choice click did.
type PickOutcome struct {
	Fight    *models.PveFight
	Events   []duel.Event
	Finished bool
	Notes    []string
}

// FightCache maps fight ids to their running fight. On a miss — a restart or
// an eviction — the fight is rebuilt from the stored row by replaying the
// resolved choices: same seed and choices give identical state, which the
// engine guarantees and tests.
//
// A fight is only ever touched by one goroutine at a time: the pick writes
// serialise on the fight's database row lock, and the timeout worker takes
// the same lock. The cache guards its map only.
type FightCache struct {
	mu  sync.Mutex
	m   map[uuid.UUID]*duel.Fight
	lib *duel.Library
}

// newFightCache builds a cache over a compiled card library.
func newFightCache(lib *duel.Library) *FightCache {
	return &FightCache{m: make(map[uuid.UUID]*duel.Fight), lib: lib}
}

// Get returns the fight of a row, rebuilding it when it is not cached.
func (c *FightCache) Get(f *models.PveFight) (*duel.Fight, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if fight, ok := c.m[f.ID]; ok {
		return fight, nil
	}

	fight, err := duels.BuildFight(c.lib, f.Fighters.V, f.Seed, f.Choices.V)
	if err != nil {
		return nil, err
	}
	c.m[f.ID] = fight

	return fight, nil
}

// Forget drops a fight. The next Get rebuilds it from the stored row, which
// is the source of truth.
func (c *FightCache) Forget(id uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.m, id)
}

// Engine carries the shared fight services: the fight cache and the deps.
// The command handlers and the timeout workers call the same code paths, so
// a click and a deadline behave identically.
type Engine struct {
	deps     *deps.Deps
	cache    *FightCache
	renderer Renderer
}

// current is the engine registered at startup; the command package reads it
// through Current, like the duels engine does.
var current *Engine

// Current returns the engine registered at startup, or nil.
func Current() *Engine { return current }

// NewEngine builds the engine over the deps' card library. Call
// RegisterWorkers once with it.
func NewEngine(d *deps.Deps) (*Engine, error) {
	if d.DuelLib == nil {
		return nil, errors.New("pve: no card library in deps")
	}
	e := &Engine{deps: d, cache: newFightCache(d.DuelLib)}
	current = e
	return e, nil
}

// SetRenderer attaches the public-message renderer.
func (e *Engine) SetRenderer(r Renderer) { e.renderer = r }

func (e *Engine) log() *slog.Logger { return slog.Default() }

// ScheduleTurn queues the job that applies a missed turn deadline, unique
// per fight and turn.
func (e *Engine) ScheduleTurn(ctx context.Context, f *models.PveFight, turn int, at time.Time) {
	_, err := e.deps.Jobs.Insert(ctx, TurnTimeoutArgs{FightID: f.ID, Turn: turn}, insertOpts(at))
	if err != nil {
		e.log().Error("could not schedule grimm turn timeout", "err", err, "fight_id", f.ID)
	}
}

// seed is a random uint64, stored as a positive bigint.
func seed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Crypto randomness failing should not stop a fight.
		return time.Now().UnixNano()
	}
	return int64(binary.LittleEndian.Uint64(b[:]) &^ (1 << 63))
}

// Start opens a fight against a Grimm. It locks the player's row, refuses a
// second active fight, snapshots the selected card while it is still
// available, and rolls the Grimm's rarity like a box. The caller picks the
// Grimm's type and level.
func (e *Engine) Start(ctx context.Context, playerID string, kind models.PveKind, arena *models.Arena, grimmType string, grimmLevel int64) (*models.PveFight, error) {
	var created *models.PveFight
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		p, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			IncludeOne(&models.Players.SelectedCard).
			Single(ctx)
		if err != nil {
			return err
		}

		open, err := openFightInTx(ctx, tx, playerID)
		if err != nil {
			return err
		}
		if open != nil {
			return ErrNotOpen
		}

		if p.SelectedCard == nil {
			return ErrNoSelectedCard
		}
		card := p.SelectedCard
		if !card.Available {
			return ErrCardUnavailable
		}
		if _, err := cardDef(card.CardType); err != nil {
			return err
		}
		if _, err := cardDef(grimmType); err != nil {
			return err
		}

		f := &models.PveFight{
			PlayerID: playerID,
			CardID:   card.ID,
			Kind:     kind,
			Fighters: ant.JSON[[]models.DuelFighter]{V: []models.DuelFighter{
				snapshot(card),
				grimmSnapshot(grimmType, grimmLevel),
			}},
			Seed:         seed(),
			Status:       models.PveActive,
			TurnDeadline: time.Now().Add(TurnTimeout),
		}
		if arena != nil {
			f.ArenaID = &arena.ID
		}
		if err := tx.PveFights.Insert(ctx, f); err != nil {
			return err
		}
		created = f
		return nil
	})
	if err != nil {
		return nil, err
	}

	e.ScheduleTurn(ctx, created, 1, created.TurnDeadline)
	return created, nil
}

// Fight returns a fight's running fight, rebuilding it when needed.
func (e *Engine) Fight(f *models.PveFight) (*duel.Fight, error) {
	return e.cache.Get(f)
}

// OpenFight finds a player's active fight, nil when they have none.
func (e *Engine) OpenFight(ctx context.Context, playerID string) (*models.PveFight, error) {
	return openFightInTx(ctx, e.deps.DB, playerID)
}

// SideChoices is a fight's legal choices for its player this turn.
func (e *Engine) SideChoices(ctx context.Context, fightID uuid.UUID, userID string) (*models.PveFight, []duel.Choice, error) {
	f, err := e.deps.DB.PveFights.Find(ctx, fightID)
	if err != nil {
		return nil, nil, err
	}
	if f.PlayerID != userID {
		return nil, nil, ErrWrongPlayer
	}
	if f.Status != models.PveActive {
		return nil, nil, errors.New("pve: the fight is over")
	}

	fight, err := e.cache.Get(f)
	if err != nil {
		return nil, nil, err
	}
	return f, fight.Choices(duel.SideA), nil
}

// SetMessage records the public message a fight lives in.
func (e *Engine) SetMessage(ctx context.Context, fightID uuid.UUID, channelID, messageID string) error {
	_, err := e.deps.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ID, fightID)).
		Update(ctx,
			ant.Set(&models.PveFights.ChannelID, channelID),
			ant.Set(&models.PveFights.MessageID, messageID),
		)
	return err
}

// update refreshes the public message when a renderer is attached.
func (e *Engine) update(ctx context.Context, f *models.PveFight, events []duel.Event, notes []string) {
	if e.renderer == nil {
		return
	}
	e.renderer.UpdateMessage(ctx, f, events, notes)
}

// Pick plays one turn: the player's choice and the Grimm's greedy answer
// resolve at once, under the row lock, so two clicks on the same turn
// resolve it once.
func (e *Engine) Pick(ctx context.Context, fightID uuid.UUID, userID, choice string, turn int) (PickOutcome, error) {
	var (
		out    PickOutcome
		notes  []string
		events []duel.Event
		levels levelUps
	)
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		f, err := loadFightTx(ctx, tx, fightID)
		if err != nil {
			return err
		}
		if f.PlayerID != userID {
			return ErrWrongPlayer
		}

		state := FromFight(f)
		if state.Finished || state.Status != models.PveActive {
			return errors.New("pve: the fight is over")
		}
		if state.Turn() != turn {
			return fmt.Errorf("pve: that turn already happened")
		}

		fight, err := e.cache.Get(f)
		if err != nil {
			// A fighter snapshot names a card that is gone, or the replay
			// broke: the fight ends as a draw, no rewards.
			if err := e.endDrawTx(ctx, tx, f, &notes); err != nil {
				return err
			}
			out.Fight, out.Finished, out.Notes = f, true, notes
			return nil
		}

		parsed := duels.ParseChoice(choice)
		if !duels.Legal(fight, duel.SideA, parsed) {
			return errors.New("pve: that move is no longer available")
		}

		state = state.Picked()
		state, events, err = e.playTurnTx(ctx, tx, f, state, fight, parsed)
		if err != nil {
			return err
		}

		if state.Finished && f.Kind == models.PveKindSolo && *state.Result == models.PveResultWin {
			granted, grantedLevels, err := grantRewardsTx(ctx, tx, f)
			if err != nil {
				return err
			}
			notes = append(notes, granted...)
			levels = grantedLevels
		}

		out.Fight = f
		out.Events = events
		out.Finished = state.Finished
		out.Notes = notes
		return nil
	})
	if err != nil || out.Finished {
		// A failed transaction may have advanced the cached fight past the
		// stored state; a finished one is never needed again.
		e.cache.Forget(fightID)
	}
	if err != nil {
		return out, err
	}

	if !out.Finished {
		turn := len(out.Fight.Choices.V) + 1
		e.ScheduleTurn(ctx, out.Fight, turn, out.Fight.TurnDeadline)
	}
	dispatchLevelUps(e.deps, levels)
	return out, nil
}

// playTurnTx plays the player's choice and the Grimm's greedy reply through
// the engine, stores the pair and the boss damage, reports the damage to the
// arena pool in the same transaction, and finishes the fight when the engine
// ended it. It saves the row, so the arena sees the turn.
func (e *Engine) playTurnTx(ctx context.Context, tx *models.DB, f *models.PveFight, state State, fight *duel.Fight, playerChoice duel.Choice) (State, []duel.Event, error) {
	grimmDef, err := cardDef(f.Fighters.V[grimmSide].CardType)
	if err != nil {
		return state, nil, err
	}

	grimmChoice := ai.Greedy(fight, duel.SideB, grimmDef)
	before := fight.Snapshot(duel.SideB).Health
	turnEvents, err := fight.Resolve(playerChoice, grimmChoice)
	if err != nil {
		// The choices were validated a moment ago, so an error here means a
		// script blew up the fight, which the engine ends itself.
		if _, over := fight.Result(); !over {
			return state, nil, fmt.Errorf("pve: resolve turn: %w", err)
		}
	}
	lost := before - fight.Snapshot(duel.SideB).Health
	if lost < 0 {
		lost = 0
	}

	state = state.ResolveTurn(models.DuelChoices{
		duels.ChoiceString(playerChoice),
		duels.ChoiceString(grimmChoice),
	})
	f.BossDamage += lost

	if result, over := fight.Result(); over {
		state = finishFromEngine(state, result)
	} else {
		// The next turn waits a fresh TurnTimeout.
		f.TurnDeadline = time.Now().Add(TurnTimeout)
	}
	state.Apply(f)

	if err := saveFightTx(ctx, tx, f); err != nil {
		return state, nil, err
	}

	// The arena pool takes the boss's damage in the same transaction, after
	// the turn is saved, so an arena ending here sees every fight's state.
	if f.Kind == models.PveKindArena && lost > 0 && OnBossDamage != nil {
		arenaWon, err := OnBossDamage(ctx, tx, f, lost)
		if err != nil {
			return state, nil, err
		}
		if arenaWon {
			// EndForArena finished this fight with the arena: pick up its
			// outcome.
			refreshed, err := loadFightTx(ctx, tx, f.ID)
			if err != nil {
				return state, nil, err
			}
			*f = *refreshed
			state = FromFight(f)
		}
	}

	return state, turnEvents, nil
}

// saveFightTx writes the fight's state fields to its row: the replayed
// choices, the boss damage, the missed counter, the outcome and the deadline.
// The row is the source of truth; a restart rebuilds the fight from it.
func saveFightTx(ctx context.Context, tx *models.DB, f *models.PveFight) error {
	_, err := tx.PveFights.UpdateMany(ctx, []*models.PveFight{f},
		ant.F(&models.PveFights.Choices),
		ant.F(&models.PveFights.BossDamage),
		ant.F(&models.PveFights.Missed),
		ant.F(&models.PveFights.Status),
		ant.F(&models.PveFights.Result),
		ant.F(&models.PveFights.TurnDeadline),
	)
	return err
}

// endDrawTx ends an active fight as a draw with no rewards: a fighter
// snapshot names a card that no longer exists, or the replay broke.
func (e *Engine) endDrawTx(ctx context.Context, tx *models.DB, f *models.PveFight, notes *[]string) error {
	state := FromFight(f).Finish(models.PveResultDraw)
	state.Apply(f)

	if err := saveFightTx(ctx, tx, f); err != nil {
		return err
	}
	e.log().Warn("grimm fight ended as a draw", "fight_id", f.ID)
	if notes != nil {
		*notes = append(*notes, "The fight could not continue: a card changed under it.")
	}
	return nil
}

// Flee ends the player's active fight as fled. It is a no-op when they have
// none.
func (e *Engine) Flee(ctx context.Context, playerID string) error {
	var fled *models.PveFight
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		f, err := openFightInTx(ctx, tx, playerID)
		if err != nil {
			return err
		}
		if f == nil {
			return nil
		}

		state := FromFight(f).Finish(models.PveResultFled)
		state.Apply(f)

		if err := saveFightTx(ctx, tx, f); err != nil {
			return err
		}
		fled = f
		return nil
	})
	if err != nil {
		return err
	}

	if fled != nil {
		e.cache.Forget(fled.ID)
		e.update(ctx, fled, nil, []string{"You fled the fight."})
	}
	return nil
}

// TurnTimeout is the turn deadline: a fight whose turn moved on is left
// alone, otherwise the player's first legal move plays and the Grimm
// answers. Two consecutive misses flee the fight.
func (e *Engine) TurnTimeout(ctx context.Context, fightID uuid.UUID, turn int) error {
	var (
		updated  *models.PveFight
		events   []duel.Event
		notes    []string
		levels   levelUps
		finished bool
	)
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		f, err := loadFightTx(ctx, tx, fightID)
		if err != nil {
			if models.IsNotFound(err) {
				return nil
			}
			return err
		}

		state := FromFight(f)
		if state.Finished || state.Status != models.PveActive || state.Turn() != turn {
			return nil // the turn resolved in time, or the fight moved on
		}

		fight, err := e.cache.Get(f)
		if err != nil {
			if err := e.endDrawTx(ctx, tx, f, &notes); err != nil {
				return err
			}
			updated, finished = f, true
			return nil
		}

		// The move a player who lets the deadline pass plays.
		choices := fight.Choices(duel.SideA)
		if len(choices) == 0 {
			if err := e.endDrawTx(ctx, tx, f, &notes); err != nil {
				return err
			}
			updated, finished = f, true
			return nil
		}

		state = state.MissedTurn()
		state, events, err = e.playTurnTx(ctx, tx, f, state, fight, choices[0])
		if err != nil {
			return err
		}

		if state.Finished && f.Kind == models.PveKindSolo && *state.Result == models.PveResultWin {
			granted, grantedLevels, err := grantRewardsTx(ctx, tx, f)
			if err != nil {
				return err
			}
			notes = append(notes, granted...)
			levels = grantedLevels
		}

		updated = f
		finished = state.Finished
		return nil
	})
	if err != nil || finished {
		// A failed transaction may have advanced the cached fight past the
		// stored state; a finished one is never needed again.
		e.cache.Forget(fightID)
	}
	if err != nil {
		return err
	}

	if updated == nil {
		return nil
	}
	e.update(ctx, updated, events, notes)
	dispatchLevelUps(e.deps, levels)
	if !finished {
		next := len(updated.Choices.V) + 1
		e.ScheduleTurn(ctx, updated, next, updated.TurnDeadline)
	}
	return nil
}

// EndForArena finishes every still-active fight of an arena inside the given
// transaction: the arena ended, won or timed out, and its fights stop with
// it. It returns the fights it ended.
func (e *Engine) EndForArena(ctx context.Context, tx *models.DB, arenaID uuid.UUID, result models.PveResult) ([]*models.PveFight, error) {
	fights, err := tx.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arenaID), ant.Eq(&models.PveFights.Status, models.PveActive)).
		ForUpdate().
		All(ctx)
	if err != nil {
		return nil, err
	}

	for _, f := range fights {
		state := FromFight(f).Finish(result)
		state.Apply(f)
		if err := saveFightTx(ctx, tx, f); err != nil {
			return nil, err
		}
		e.cache.Forget(f.ID)
	}
	return fights, nil
}
