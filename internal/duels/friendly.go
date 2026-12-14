package duels

import (
	"errors"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// FriendlyError maps engine errors to short user-facing messages, empty when
// the error should bubble to a generic handler.
func FriendlyError(err error) string {
	switch {
	case errors.Is(err, ErrWrongPlayer):
		return "This duel is not yours."
	case errors.Is(err, ErrNotOpen):
		return "A duel is already in progress."
	case errors.Is(err, models.ErrNoPlayer):
		return "You cannot use this yet."
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "already locked in a move"):
		return "You already locked in a move for this turn."
	case strings.Contains(msg, "that move is no longer available"):
		return "That move is no longer available."
	case strings.Contains(msg, "no longer available"),
		strings.Contains(msg, "not accepted yet"),
		strings.Contains(msg, "the duel is over"),
		strings.Contains(msg, "a card changed under it"):
		return "This duel is no longer available."
	case strings.Contains(msg, "select a card"):
		return "Select a card with /select first."
	}
	return ""
}
