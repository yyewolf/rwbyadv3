// Package duels puts the duel engine in front of players: it stores fights
// as their inputs, replays them to resume, runs the timeouts as River jobs
// and hands out the rewards.
package duels

import (
	"errors"
	"fmt"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Side is one of the two fighters: 0 is the challenger, 1 the opponent.
type Side int

const (
	SideChallenger Side = 0
	SideOpponent   Side = 1
)

// Sentinel choice strings, as stored in the row and carried in component ids.
const choiceSemblance = "semblance"

// ErrWrongPlayer is returned when someone acts on a duel that is not theirs.
var ErrWrongPlayer = errors.New("duels: not your duel")

// ErrNotOpen is returned when a player already has a pending or active duel.
var ErrNotOpen = errors.New("duels: a duel is already in progress")

// State is the part of a duel the pure functions below transition. It is a
// copy of the row's state fields, so transitions are table-testable without
// a database.
type State struct {
	Status    models.DuelStatus
	Choices   []models.DuelChoices
	Pending   [2]*string
	Missed    [2]int
	Winner    int // the winning side, -1 for a draw or while unfinished
	Finished  bool
	EndReason models.DuelEndReason
}

// FromDuel reads the state fields of a row.
func FromDuel(d *models.Duel) State {
	s := State{
		Status:   d.Status,
		Choices:  append([]models.DuelChoices(nil), d.Choices.V...),
		Winner:   -1,
		Missed:   [2]int{d.MissedA, d.MissedB},
		Pending:  [2]*string{d.PendingA.V, d.PendingB.V},
		Finished: d.Status == models.DuelFinished,
	}
	if d.EndReason != nil {
		s.EndReason = *d.EndReason
	}
	if s.Finished {
		if d.WinnerID == nil {
			s.Winner = -1
		} else if *d.WinnerID == d.ChallengerID {
			s.Winner = int(SideChallenger)
		} else {
			s.Winner = int(SideOpponent)
		}
	}
	return s
}

// Apply writes a state back to its row.
func (s State) Apply(d *models.Duel) {
	d.Status = s.Status
	d.Choices.V = s.Choices
	d.PendingA.V, d.PendingB.V = s.Pending[0], s.Pending[1]
	d.MissedA, d.MissedB = s.Missed[0], s.Missed[1]
	if s.Finished {
		d.Status = models.DuelFinished
		reason := s.EndReason
		d.EndReason = &reason
		if s.Winner >= 0 {
			winner := d.ChallengerID
			if s.Winner == int(SideOpponent) {
				winner = d.OpponentID
			}
			d.WinnerID = &winner
		}
	} else {
		d.WinnerID = nil
		d.EndReason = nil
	}
}

// Turn is the number of the turn the duel waits on, starting at 1.
func (s State) Turn() int { return len(s.Choices) + 1 }

// SideOf reports which side a player fights on, or -1.
func (s State) SideOf(playerID string, d *models.Duel) Side {
	switch playerID {
	case d.ChallengerID:
		return SideChallenger
	case d.OpponentID:
		return SideOpponent
	}
	return -1
}

func (s State) validateActive() error {
	switch s.Status {
	case models.DuelActive:
		return nil
	case models.DuelPending:
		return errors.New("duels: the challenge is not accepted yet")
	case models.DuelFinished, models.DuelDeclined, models.DuelExpired:
		return errors.New("duels: the duel is over")
	}
	return fmt.Errorf("duels: unknown status %q", s.Status)
}

// Accept turns a pending duel active.
func (s State) Accept() (State, error) {
	if s.Status != models.DuelPending {
		return s, errors.New("duels: the challenge is no longer available")
	}
	s.Status = models.DuelActive
	return s, nil
}

// Decline turns a pending duel declined.
func (s State) Decline() (State, error) {
	if s.Status != models.DuelPending {
		return s, errors.New("duels: the challenge is no longer available")
	}
	s.Status = models.DuelDeclined
	return s, nil
}

// Expire turns a still-pending duel expired.
func (s State) Expire() (State, error) {
	if s.Status != models.DuelPending {
		return s, nil // accepted meanwhile: nothing to do
	}
	s.Status = models.DuelExpired
	return s, nil
}

// RecordChoice locks one side's move for the current turn. A choice made in
// time resets the side's missed counter.
func (s State) RecordChoice(side Side, choice string) (State, error) {
	if err := s.validateActive(); err != nil {
		return s, err
	}
	if s.Pending[side] != nil {
		return s, errors.New("duels: you already locked in a move for this turn")
	}
	s.Pending[side] = &choice
	s.Missed[side] = 0
	return s, nil
}

// ResolveTurn stores the locked pair and opens the next turn. The engine
// must have resolved the same pair before this runs.
func (s State) ResolveTurn() State {
	s.Choices = append(s.Choices, models.DuelChoices{*s.Pending[0], *s.Pending[1]})
	s.Pending = [2]*string{nil, nil}
	return s
}

// bothLocked reports whether both sides picked a move.
func (s State) bothLocked() bool { return s.Pending[0] != nil && s.Pending[1] != nil }

// Finish records the outcome.
func (s State) Finish(winner int, reason models.DuelEndReason) State {
	s.Finished = true
	s.Status = models.DuelFinished
	s.Winner = winner
	s.EndReason = reason
	return s
}

// Forfeit ends the duel with the other side winning.
func (s State) Forfeit(side Side) State {
	return s.Finish(int(1-side), models.DuelEndForfeit)
}

// Draw ends the duel without a winner, under the given reason.
func (s State) Draw(reason models.DuelEndReason) State {
	return s.Finish(-1, reason)
}

// TimeoutTurn applies one missed turn deadline: each side that has not
// picked gets the fallback move, one of the first legal choices, and its
// missed counter goes up. Two consecutive misses forfeit; if both sides hit
// the limit, the duel is a draw. When the duel continues the pair is left
// locked in Pending: the caller plays it through the engine, which then
// calls ResolveTurn. Resolving it here too would clear the pair first.
func (s State) TimeoutTurn(fallback [2]string) State {
	for side := SideChallenger; side <= SideOpponent; side++ {
		if s.Pending[side] == nil {
			choice := fallback[side]
			s.Pending[side] = &choice
			s.Missed[side]++
		}
	}

	switch {
	case s.Missed[SideChallenger] >= 2 && s.Missed[SideOpponent] >= 2:
		return s.Draw(models.DuelEndTimeout)
	case s.Missed[SideChallenger] >= 2:
		return s.Finish(int(SideOpponent), models.DuelEndTimeout)
	case s.Missed[SideOpponent] >= 2:
		return s.Finish(int(SideChallenger), models.DuelEndTimeout)
	}

	return s
}
