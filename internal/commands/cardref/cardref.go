// Package cardref turns what a player types as a card reference — a 1-based
// number, as /inventory numbers the available cards, or the word "latest" —
// into a card of their inventory.
package cardref

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Latest is the keyword that refers to the most recently obtained card.
const Latest = "latest"

// ErrNotACardRef is returned by Parse when the text is neither a number nor
// the "latest" keyword.
var ErrNotACardRef = errors.New("not a card reference")

// Ref is a parsed card reference. Number is 1-based, as /inventory numbers
// the cards; Latest picks the most recently obtained card instead.
type Ref struct {
	Latest bool
	Number int
}

// Empty reports whether no card was referenced at all.
func (r Ref) Empty() bool { return !r.Latest && r.Number == 0 }

// String renders the reference back to what a player would type.
func (r Ref) String() string {
	if r.Latest {
		return Latest
	}
	return strconv.Itoa(r.Number)
}

// Parse parses a card reference: a 1-based number or the word "latest".
// Empty text is an empty reference. Numbers below 1 parse fine and are left
// for the command to reject, so /info can keep its "no number = selected
// card" behaviour.
func Parse(s string) (Ref, error) {
	trimmed := strings.TrimSpace(strings.ToLower(s))
	if trimmed == "" {
		return Ref{}, nil
	}

	if trimmed == Latest {
		return Ref{Latest: true, Number: 1}, nil
	}

	number, err := strconv.Atoi(trimmed)
	if err != nil {
		return Ref{}, fmt.Errorf("%w: %q", ErrNotACardRef, s)
	}

	return Ref{Number: number}, nil
}

// Resolve loads the referenced card from a player's inventory, among the
// available cards, in the same order /inventory and /info number them: by
// position. "Latest" picks the most recently obtained card.
func Resolve(ctx context.Context, db *models.DB, playerID string, ref Ref) (*models.Card, error) {
	query := models.WithCardDetails(db.PlayerCards(playerID)).
		Where(ant.Eq(&models.Cards.Available, true))

	if ref.Latest {
		query = query.OrderByDesc(&models.Cards.OwnedAt).ThenByDesc(&models.Cards.Position)
	}

	return query.Offset(ref.Number - 1).First(ctx)
}

// ErrNoSuchCard is returned by Find when the player has no available card
// at the referenced position.
var ErrNoSuchCard = errors.New("no such card")

// Find parses what a player typed and loads the card it names. A typo or an
// empty or non-positive number is ErrNotACardRef, a position past the end
// ErrNoSuchCard: Explain turns either into what to tell the player.
func Find(ctx context.Context, db *models.DB, playerID, text string) (*models.Card, error) {
	ref, err := Parse(text)
	if err != nil {
		return nil, err
	}
	if ref.Empty() || ref.Number < 1 {
		return nil, fmt.Errorf("%w: %q", ErrNotACardRef, text)
	}

	card, err := Resolve(ctx, db, playerID, ref)
	if models.IsNotFound(err) {
		return nil, ErrNoSuchCard
	}
	return card, err
}

// Explain tells the player what was wrong with their card reference, when
// err is one of Find's mistakes rather than a real failure.
func Explain(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrNotACardRef):
		return "Please give a card number, as /inventory shows it, or latest.", true
	case errors.Is(err, ErrNoSuchCard):
		return "Sorry, you do not have a card with this number...", true
	}
	return "", false
}
