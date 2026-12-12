package models

import (
	"context"
	"uuid"

	"github.com/skudra-go/ant"
)

// Shared query starts and single-row updates. They work on the root
// database and inside a transaction alike, as tx is a *DB too.

// PlayerCards is every card a player owns, in inventory order.
func (db *DB) PlayerCards(playerID string) *ant.Query[Card] {
	return db.Cards.Where(ant.Eq(&Cards.PlayerID, playerID)).OrderBy(&Cards.Position)
}

// WithCardDetails loads what a card needs to be shown: its type and stats.
func WithCardDetails(q *ant.Query[Card]) *ant.Query[Card] {
	return q.IncludeOne(&Cards.Type).IncludeOne(&Cards.Stats)
}

// UpdatePlayer writes assignments to one player.
func (db *DB) UpdatePlayer(ctx context.Context, id string, set ...ant.Assignment) error {
	_, err := db.Players.Where(ant.Eq(&Players.ID, id)).Update(ctx, set...)
	return err
}

// UpdateCard writes assignments to one card.
func (db *DB) UpdateCard(ctx context.Context, id uuid.UUID, set ...ant.Assignment) error {
	_, err := db.Cards.Where(ant.Eq(&Cards.ID, id)).Update(ctx, set...)
	return err
}

// GetOrCreateDaily is a player's daily reward state, created when missing:
// players begun before /begin made one still vote and claim.
func (db *DB) GetOrCreateDaily(ctx context.Context, playerID string) (*Daily, error) {
	daily, err := db.Dailies.Where(ant.Eq(&Dailies.PlayerID, playerID)).Single(ctx)
	if !IsNotFound(err) {
		return daily, err
	}

	// A concurrent creator may have made the row: keep theirs.
	_, err = db.Dailies.Upsert(ctx, &Daily{PlayerID: playerID}, ant.OnConflict(&Dailies.PlayerID).DoNothing())
	if err != nil {
		return nil, err
	}

	return db.Dailies.Where(ant.Eq(&Dailies.PlayerID, playerID)).Single(ctx)
}

// AvailableCard is a player's n-th card (from 1) among those in their
// inventory, as /inventory numbers them.
func (db *DB) AvailableCard(ctx context.Context, playerID string, n int) (*Card, error) {
	return db.PlayerCards(playerID).
		Where(ant.Eq(&Cards.Available, true)).
		Offset(n - 1).
		First(ctx)
}

// IsSelected reports whether a card is the player's selected card.
func (p *Player) IsSelected(cardID uuid.UUID) bool {
	return p.SelectedCardID != nil && *p.SelectedCardID == cardID
}
