package pve

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duel/ai"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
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

// PickOutcome is what a choice click did.
type PickOutcome struct {
	Fight    *models.PveFight
	Events   []duel.Event
	Finished bool
	Notes    []string
}

// Deps is what the fight engine reads: the fight rows and the reward
// bookkeeping from the database, the job client the timeout jobs and the
// level up notifications queue on, and the compiled card library the fights
// run on.
type Deps struct {
	// Rand rolls the Grimm to fight, its level and rarity, and the XP
	// rewards; NewEngine refuses a nil one.
	Rand    lootkit.Source
	DB      *models.DB
	Jobs    *jobs.Client
	DuelLib *duel.Library
}

// Engine carries the shared fight services: the fight cache and the deps.
// The command handlers and the timeout workers call the same code paths, so
// a click and a deadline behave identically.
type Engine struct {
	deps    Deps
	cache   *duels.FightCache
	payouts duels.Payouts
}

// PayoutOf is what a fight that just ended paid a side: the player's, since
// the Grimm is never paid.
func (e *Engine) PayoutOf(fightID uuid.UUID, side int) duels.Payout {
	return e.payouts.Of(fightID, side)
}

// NewEngine builds the engine over the deps' card library. Call
// RegisterWorkers once with it.
func NewEngine(d Deps) (*Engine, error) {
	if d.DuelLib == nil {
		return nil, errors.New("pve: no card library in deps")
	}
	if d.Rand == nil {
		return nil, errors.New("pve: no random source in deps")
	}
	return &Engine{deps: d, cache: duels.NewFightCache(d.DuelLib)}, nil
}

func (e *Engine) log() *slog.Logger { return slog.Default() }

// ScheduleTurn queues the job that applies a missed turn deadline, unique
// per fight and turn.
func (e *Engine) ScheduleTurn(ctx context.Context, f *models.PveFight, turn int, at time.Time) {
	_, err := e.deps.Jobs.Insert(ctx, TurnTimeoutArgs{FightID: f.ID, Turn: turn}, jobs.UniqueAt(at))
	if err != nil {
		e.log().Error("could not schedule grimm turn timeout", "err", err, "fight_id", f.ID)
	}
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
				grimmSnapshot(e.deps.Rand, grimmType, grimmLevel),
			}},
			Seed:         duels.NewSeed(),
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

// Fight builds the fight as its row has it, for the caller alone to read.
func (e *Engine) Fight(f *models.PveFight) (*duel.Fight, error) {
	return duels.BuildFight(e.deps.DuelLib, f.Fighters.V, f.Seed, f.Choices.V)
}

// OpenFight finds a player's active fight, nil when they have none.
func (e *Engine) OpenFight(ctx context.Context, playerID string) (*models.PveFight, error) {
	return openFightInTx(ctx, e.deps.DB, playerID)
}

// Load reads a fight's row by id.
func (e *Engine) Load(ctx context.Context, id uuid.UUID) (*models.PveFight, error) {
	return e.deps.DB.PveFights.Find(ctx, id)
}

// Library is the compiled card library the fight cache builds over.
func (e *Engine) Library() *duel.Library { return e.deps.DuelLib }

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

		fight, err := e.cache.Get(f.ID, f.Fighters.V, f.Seed, f.Choices.V)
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
			granted, grantedLevels, err := e.grantRewardsTx(ctx, tx, f)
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
	dispatchLevelUps(e.deps.Jobs, levels)
	return out, nil
}

// playTurnTx plays the player's choice and the Grimm's greedy reply through
// the engine, stores the pair and the boss damage, and finishes the fight
// when the engine ended it. It saves the row, so the player's history sees
// the turn.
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
	e.payouts.Put(f.ID, [2]duels.Payout{{Notes: []string{duels.BrokenNote}}})
	if notes != nil {
		*notes = append(*notes, duels.BrokenNote)
	}
	return nil
}

// Flee ends the player's active solo fight as fled. It is a no-op when they
// have none: arena fights belong to their arena, which ends them itself.
func (e *Engine) Flee(ctx context.Context, playerID string) error {
	var fled *models.PveFight
	err := e.deps.DB.Tx(ctx, func(tx *models.DB) error {
		f, err := openSoloInTx(ctx, tx, playerID)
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
	}
	return nil
}

// TurnTimeout is the turn deadline: a fight whose turn moved on is left
// alone, otherwise the player's first legal move plays and the Grimm
// answers. Two consecutive misses flee the fight.
func (e *Engine) TurnTimeout(ctx context.Context, fightID uuid.UUID, turn int) error {
	var (
		updated  *models.PveFight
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

		fight, err := e.cache.Get(f.ID, f.Fighters.V, f.Seed, f.Choices.V)
		if err != nil {
			if err := e.endDrawTx(ctx, tx, f, nil); err != nil {
				return err
			}
			updated, finished = f, true
			return nil
		}

		// The move a player who lets the deadline pass plays.
		choices := fight.Choices(duel.SideA)
		if len(choices) == 0 {
			if err := e.endDrawTx(ctx, tx, f, nil); err != nil {
				return err
			}
			updated, finished = f, true
			return nil
		}

		state = state.MissedTurn()
		state, _, err = e.playTurnTx(ctx, tx, f, state, fight, choices[0])
		if err != nil {
			return err
		}

		if state.Finished && f.Kind == models.PveKindSolo && *state.Result == models.PveResultWin {
			_, grantedLevels, err := e.grantRewardsTx(ctx, tx, f)
			if err != nil {
				return err
			}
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
	dispatchLevelUps(e.deps.Jobs, levels)
	if !finished {
		next := len(updated.Choices.V) + 1
		e.ScheduleTurn(ctx, updated, next, updated.TurnDeadline)
	}
	return nil
}
