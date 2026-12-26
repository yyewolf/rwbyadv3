// Package pve puts the duel engine in front of computer-played Grimm: it
// stores fights as their inputs, replays them to resume, runs the turn
// timeouts as River jobs and hands out the solo rewards. Arenas build on it.
package pve

import (
	"context"
	"fmt"
	"math"

	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The fighters of a PvE fight: the player's card first, the Grimm second.
const (
	playerSide = 0
	grimmSide  = 1
)

// State is the part of a fight the pure functions below transition. It is a
// copy of the row's state fields, so transitions are table-testable without
// a database.
type State struct {
	Status   models.PveStatus
	Choices  []models.DuelChoices
	Missed   int
	Result   *models.PveResult
	Finished bool
}

// FromFight reads the state fields of a row.
func FromFight(f *models.PveFight) State {
	return State{
		Status:   f.Status,
		Choices:  append([]models.DuelChoices(nil), f.Choices.V...),
		Missed:   f.Missed,
		Result:   f.Result,
		Finished: f.Status == models.PveFinished,
	}
}

// Apply writes a state back to its row.
func (s State) Apply(f *models.PveFight) {
	f.Status = s.Status
	f.Choices.V = s.Choices
	f.Missed = s.Missed
	f.Result = s.Result
}

// Turn is the number of the turn the fight waits on, starting at 1.
func (s State) Turn() int { return len(s.Choices) + 1 }

// Picked records a choice made in time: it resets the missed counter.
func (s State) Picked() State {
	s.Missed = 0
	return s
}

// ResolveTurn stores one resolved turn: the player's and the Grimm's moves.
func (s State) ResolveTurn(pair models.DuelChoices) State {
	s.Choices = append(s.Choices, pair)
	return s
}

// Finish records the outcome.
func (s State) Finish(result models.PveResult) State {
	s.Finished = true
	s.Status = models.PveFinished
	r := result
	s.Result = &r
	return s
}

// MissedTurn counts one resolved timeout turn: at two consecutive misses the
// fight flees. The caller has already played the fallback pair through the
// engine when this runs.
func (s State) MissedTurn() State {
	s.Missed++
	if s.Missed >= 2 {
		return s.Finish(models.PveResultFled)
	}
	return s
}

// finishFromEngine reads the engine result into the state's outcome: the
// Grimm's health hitting 0 wins, the player's loses, a turn cap or a blown
// script is a draw.
func finishFromEngine(state State, result duel.Result) State {
	switch {
	case result.Reason == duel.EndScriptError:
		return state.Finish(models.PveResultDraw)
	case result.Winner == grimmSide:
		return state.Finish(models.PveResultLoss)
	case result.Winner == playerSide:
		return state.Finish(models.PveResultWin)
	default:
		return state.Finish(models.PveResultDraw)
	}
}

// GrimmLevel rolls a Grimm's level near the card's: the card's level ± 2,
// never below 1.
func GrimmLevel(r lootkit.Source, cardLevel int64) int64 {
	lvl := cardLevel + int64(lootkit.Uniform(-2, 2).Int(r))
	if lvl < 1 {
		lvl = 1
	}
	return lvl
}

// grimmSnapshot builds the Grimm's fighter snapshot: the rolled type and
// level, a middle IV and a rarity rolled like a classic box.
func grimmSnapshot(r lootkit.Source, grimmType string, grimmLevel int64) models.DuelFighter {
	return models.DuelFighter{
		CardType: grimmType,
		Level:    grimmLevel,
		IV:       50,
		Rarity:   rollGrimmRarity(r),
	}
}

// rollGrimmRarity rolls a Grimm's rarity with a classic box's rarity
// dist, mapped like a loot box roll.
func rollGrimmRarity(r lootkit.Source) int {
	return int(math.Ceil(lootbox.Classic.RarityDie.Float(r)/(100.0/6.0)) - 1)
}

// snapshot builds a fighter snapshot from a card, the same fields a duel
// stores. The Value is the effective one: IV plus trained EV.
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
		return nil, fmt.Errorf("pve: card %q no longer exists", cardType)
	}
	return def, nil
}

// loadFightTx loads and locks a fight's row inside tx.
func loadFightTx(ctx context.Context, tx *models.DB, fightID uuid.UUID) (*models.PveFight, error) {
	return tx.PveFights.
		Where(ant.Eq(&models.PveFights.ID, fightID)).
		ForUpdate().
		Single(ctx)
}

// openFightInTx finds a player's active fight, nil when they have none.
func openFightInTx(ctx context.Context, tx *models.DB, playerID string) (*models.PveFight, error) {
	f, err := tx.PveFights.
		Where(ant.Eq(&models.PveFights.PlayerID, playerID), ant.Eq(&models.PveFights.Status, models.PveActive)).
		ForUpdate().
		First(ctx)
	if err == nil {
		return f, nil
	}
	if models.IsNotFound(err) {
		return nil, nil
	}
	return nil, err
}

// openSoloInTx finds a player's active solo fight, nil when they have none.
// Arena fights are not solo fights, so they never come back here: their rows
// belong to the arena, which ends them itself.
func openSoloInTx(ctx context.Context, tx *models.DB, playerID string) (*models.PveFight, error) {
	f, err := tx.PveFights.
		Where(ant.Eq(&models.PveFights.PlayerID, playerID),
			ant.Eq(&models.PveFights.Kind, models.PveKindSolo),
			ant.Eq(&models.PveFights.Status, models.PveActive)).
		ForUpdate().
		First(ctx)
	if err == nil {
		return f, nil
	}
	if models.IsNotFound(err) {
		return nil, nil
	}
	return nil, err
}
