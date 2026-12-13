package live

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrNoSelectedCard is returned by Store.Fighter when the player has no
// selected card: the hub closes their socket with 4003 and the page tells
// them to pick one with /select.
var ErrNoSelectedCard = errors.New("arenas/live: the player has no selected card")

// ErrBadSession is returned by Store.SessionPlayer when the session id does
// not name a live session; the hub closes the socket with 4004.
var ErrBadSession = errors.New("arenas/live: unknown or expired session")

// Store answers the hub's questions about a connecting player.
type Store interface {
	// Fighter is the player as they fight: their real card with its level,
	// IV, rarity and buffs. ErrNoSelectedCard when they have none yet.
	Fighter(ctx context.Context, playerID string) (Fighter, error)
	// SessionPlayer resolves a session id — the Activity's bearer token —
	// to its player. ErrBadSession when it is unknown or expired.
	SessionPlayer(ctx context.Context, sessionID string) (string, error)
}

// dbStore is the Store backed by the database: the session rows are the
// same models.Cookie rows the web login creates, so a token from the web
// module works here too.
type dbStore struct {
	db *models.DB
}

// NewDBStore builds the database-backed Store.
func NewDBStore(db *models.DB) Store {
	return dbStore{db: db}
}

func (s dbStore) SessionPlayer(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" {
		return "", ErrBadSession
	}

	cookie, err := s.db.Cookies.Find(ctx, sessionID)
	if err != nil {
		if models.IsNotFound(err) {
			return "", ErrBadSession
		}
		return "", fmt.Errorf("arenas/live: load session: %w", err)
	}
	if !cookie.ExpiresAt.After(time.Now()) {
		return "", ErrBadSession
	}
	return cookie.PlayerID, nil
}

func (s dbStore) Fighter(ctx context.Context, playerID string) (Fighter, error) {
	query := models.WithSelectedCard(s.db.Players.Where(ant.Eq(&models.Players.ID, playerID)))
	player, err := query.Single(ctx)
	if err != nil {
		return Fighter{}, fmt.Errorf("arenas/live: load player %s: %w", playerID, err)
	}

	card := player.SelectedCard
	if card == nil {
		return Fighter{}, ErrNoSelectedCard
	}
	def := cards.Cards[card.CardType]
	if def == nil {
		return Fighter{}, fmt.Errorf("arenas/live: unknown card type %q", card.CardType)
	}

	return Fighter{
		PlayerID: player.ID,
		Name:     player.Username,
		Card:     def,
		Level:    card.Level,
		IV:       card.IndividualValue,
		Rarity:   card.Rarity,
		Buffs:    card.Buffs,
	}, nil
}
