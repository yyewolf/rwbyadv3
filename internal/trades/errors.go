package trades

import (
	"errors"
	"fmt"
)

var (
	ErrSelfTrade      = errors.New("trades: cannot trade with yourself")
	ErrNoPlayer       = errors.New("trades: player not found")
	ErrEmptyOffer     = errors.New("trades: nothing offered")
	ErrTooManyCards   = errors.New("trades: too many cards on one side")
	ErrNegativeLiens  = errors.New("trades: negative liens")
	ErrTooManyOffers  = errors.New("trades: too many open offers")
	ErrPairOpen       = errors.New("trades: an offer is already open between these players")
	ErrNotYourCard    = errors.New("trades: a card is not yours")
	ErrTheirCard      = errors.New("trades: a card is not theirs")
	ErrCardBusy       = errors.New("trades: a card is busy")
	ErrNotEnoughLiens = errors.New("trades: not enough liens")
	ErrNotOpen        = errors.New("trades: offer is not open")
	ErrNotYours       = errors.New("trades: offer is not yours to act on")
	ErrYourSlots      = errors.New("trades: not enough free slots on your side")
	ErrTheirSlots     = errors.New("trades: not enough free slots on their side")
	ErrTheirLiens     = errors.New("trades: they do not have enough liens")
)

// FriendlyError maps a trade error to a short sentence shown as is, empty
// when the error should bubble to a generic handler.
func FriendlyError(err error) string {
	switch {
	case errors.Is(err, ErrSelfTrade):
		return "You cannot trade with yourself."
	case errors.Is(err, ErrNoPlayer):
		return "That player has not started playing yet."
	case errors.Is(err, ErrEmptyOffer):
		return "Add a card or some Liens to the offer."
	case errors.Is(err, ErrTooManyCards):
		return fmt.Sprintf("An offer can hold at most %d cards per side.", MaxCardsPerSide)
	case errors.Is(err, ErrNegativeLiens):
		return "Liens cannot be negative."
	case errors.Is(err, ErrTooManyOffers):
		return "You have too many open offers. Cancel one first."
	case errors.Is(err, ErrPairOpen):
		return "There is already an open offer between you two."
	case errors.Is(err, ErrNotYourCard):
		return "One of the cards you offer is not yours."
	case errors.Is(err, ErrTheirCard):
		return "One of the cards you ask for is not theirs."
	case errors.Is(err, ErrCardBusy):
		return "A card is listed, in use or otherwise unavailable."
	case errors.Is(err, ErrNotEnoughLiens):
		return "You do not have enough Liens."
	case errors.Is(err, ErrNotOpen):
		return "This offer is no longer open."
	case errors.Is(err, ErrNotYours):
		return "This offer is not yours to act on."
	case errors.Is(err, ErrYourSlots):
		return "You do not have enough free backpack slots."
	case errors.Is(err, ErrTheirSlots):
		return "They do not have enough free backpack slots."
	case errors.Is(err, ErrTheirLiens):
		return "They do not have enough Liens."
	}
	return ""
}
