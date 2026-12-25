// Package missions runs the missions and hunts: a player sends one of their
// available cards away for a while, then it comes back with rewards. A hunt
// is the longer, riskier expedition. The /mission and /hunt commands and the
// Activity both start them here.
package missions

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	// How long each expedition runs.
	missionDuration = time.Hour
	huntDuration    = 4 * time.Hour
)

// Durations is how long each kind of expedition runs.
var Durations = map[models.ExpeditionKind]time.Duration{
	models.ExpeditionMission: missionDuration,
	models.ExpeditionHunt:    huntDuration,
}

var (
	// ErrAlreadyRunning says the player already has an expedition of this kind.
	ErrAlreadyRunning = errors.New("expedition already running")
	// ErrWrongKind refuses a Grimm on a mission or a character on a hunt.
	ErrWrongKind = errors.New("expedition: wrong card kind")
	// ErrSelectedCard refuses the player's selected card: it stays duelable.
	ErrSelectedCard = errors.New("expedition: the selected card cannot leave")
	// ErrCardGone says the card was listed, auctioned or traded away.
	ErrCardGone = errors.New("expedition: the card is not available")
)

// Start sends card away on an expedition of kind: the card becomes
// unavailable for the kind's duration and an end job is scheduled on the
// queue for when it comes back. StartRefusal words the errors a player can
// cause.
func Start(ctx context.Context, db *models.DB, queue *jobs.Client, currentPlayer *models.Player, card *models.Card, kind models.ExpeditionKind) (*models.Expedition, Flavor, error) {
	duration := Durations[kind]

	// Hunts send a Grimm, missions a character: refuse the wrong kind
	// before anything else.
	if !CardAllowed(kind, card.Primitive()) {
		return nil, Flavor{}, ErrWrongKind
	}

	// The selected card stays duelable: refuse it instead of
	// unselecting it.
	if currentPlayer.IsSelected(card.ID) {
		return nil, Flavor{}, ErrSelectedCard
	}

	var expedition *models.Expedition

	// The v2 story the card is living; shown on start and in the DM.
	flavor := PickFlavor(kind, rand.New(rand.NewSource(time.Now().UnixNano())))

	err := db.Tx(ctx, func(tx *models.DB) error {
		// Hold the player's row so two starts cannot both pass the
		// one-expedition-per-kind check.
		if _, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, currentPlayer.ID)).
			ForUpdate().
			Single(ctx); err != nil {
			return err
		}

		_, err := tx.Expeditions.
			Where(
				ant.Eq(&models.Expeditions.PlayerID, currentPlayer.ID),
				ant.Eq(&models.Expeditions.Kind, kind),
				ant.Eq(&models.Expeditions.Status, models.ExpeditionActive),
			).
			First(ctx)
		if err == nil {
			return ErrAlreadyRunning
		}
		if !models.IsNotFound(err) {
			return err
		}

		// Listed, auctioned or traded away since the card was resolved.
		card, err := tx.Cards.
			Where(
				ant.Eq(&models.Cards.ID, card.ID),
				ant.Eq(&models.Cards.PlayerID, currentPlayer.ID),
				ant.Eq(&models.Cards.Available, true),
			).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		expedition = &models.Expedition{
			PlayerID: currentPlayer.ID,
			CardID:   card.ID,
			Kind:     kind,
			Flavor:   flavor.ID,
			EndsAt:   time.Now().Add(duration),
			Status:   models.ExpeditionActive,
		}
		if err := tx.Expeditions.Insert(ctx, expedition); err != nil {
			return err
		}

		// The card is out of the inventory for the duration.
		if err := tx.UpdateCard(ctx, card.ID, ant.Set(&models.Cards.Available, false)); err != nil {
			return err
		}

		// Schedule end
		return scheduleEnd(ctx, queue, expedition.ID, expedition.EndsAt)
	})
	if models.IsNotFound(err) {
		err = ErrCardGone
	}
	if err != nil {
		return nil, Flavor{}, err
	}
	return expedition, flavor, nil
}

// StartRefusal is what to tell the player when err refused a Start.
func StartRefusal(err error, kind models.ExpeditionKind) (string, bool) {
	switch {
	case errors.Is(err, ErrWrongKind):
		return WrongKindMessage(kind), true
	case errors.Is(err, ErrSelectedCard):
		return "Your selected card cannot leave, select another one first.", true
	case errors.Is(err, ErrAlreadyRunning):
		return fmt.Sprintf("You already have a %s in progress.", kind), true
	case errors.Is(err, ErrCardGone):
		return "Sorry, you do not have this card available anymore...", true
	}
	return "", false
}

// CardAllowed reports whether def may go on that kind of expedition: hunts
// send a Grimm, missions a character. A card the library does not know, or
// that was written before the type field existed, counts as a character.
func CardAllowed(kind models.ExpeditionKind, def *cards.Card) bool {
	isGrimm := def != nil && def.Type == cards.CardTypeGrimm
	if kind == models.ExpeditionHunt {
		return isGrimm
	}
	return !isGrimm
}

// WrongKindMessage is the refusal a start gets when the card is the wrong
// kind, pointing at the expedition that does take it.
func WrongKindMessage(kind models.ExpeditionKind) string {
	if kind == models.ExpeditionHunt {
		return "Hunts are for Grimm, send a character on /mission."
	}
	return "Missions are for characters, send a Grimm on /hunt."
}

// KindLabel capitalizes an expedition kind for user-facing text.
func KindLabel(kind models.ExpeditionKind) string {
	s := string(kind)
	return strings.ToUpper(s[:1]) + s[1:]
}

// Title is what the expedition is called: its flavour's title when the row
// has one, else the plain kind.
func Title(e *models.Expedition) string {
	if flavor, ok := FlavorByID(e.Kind, e.Flavor); ok {
		return flavor.Title
	}
	return KindLabel(e.Kind)
}

// Active is the player's expeditions in progress, with their cards.
func Active(ctx context.Context, db *models.DB, playerID string) ([]*models.Expedition, error) {
	return db.Expeditions.
		Where(
			ant.Eq(&models.Expeditions.PlayerID, playerID),
			ant.Eq(&models.Expeditions.Status, models.ExpeditionActive),
		).
		IncludeOne(&models.Expeditions.Card, models.WithCardDetails).
		All(ctx)
}
