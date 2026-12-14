package models

import (
	"context"
	"errors"
	"uuid"

	"github.com/skudra-go/ant"
)

// Shared query starts and single-row updates. They work on the root
// database and inside a transaction alike, as tx is a *DB too.

// PlayerCards is every card a player owns, in inventory order.
func (db *DB) PlayerCards(playerID string) *ant.Query[Card] {
	return db.Cards.Where(ant.Eq(&Cards.PlayerID, playerID)).OrderBy(&Cards.Position)
}

// WithCardDetails loads what a card needs to be shown: its type.
func WithCardDetails(q *ant.Query[Card]) *ant.Query[Card] {
	return q.IncludeOne(&Cards.Type)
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

// GuildSettingFor loads a server's configuration, or the defaults when it has
// no row yet.
func (db *DB) GuildSettingFor(ctx context.Context, guildID string) (*GuildSetting, error) {
	setting, err := db.GuildSettings.Where(ant.Eq(&GuildSettings.GuildID, guildID)).First(ctx)
	if err != nil {
		if IsNotFound(err) {
			return DefaultGuildSetting(guildID), nil
		}
		return nil, err
	}

	return setting, nil
}

// SaveGuildSetting writes a server's configuration, creating its row when
// missing.
func (db *DB) SaveGuildSetting(ctx context.Context, setting *GuildSetting) error {
	_, err := db.GuildSettings.Upsert(ctx, setting, ant.OnConflict(&GuildSettings.GuildID))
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

// PlayerFavoriteCardIDs is the set of ids of the cards a player favorited.
func (db *DB) PlayerFavoriteCardIDs(ctx context.Context, playerID string) (map[uuid.UUID]bool, error) {
	favorites, err := db.CardFavorites.
		Where(ant.Eq(&CardFavorites.PlayerID, playerID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	ids := make(map[uuid.UUID]bool, len(favorites))
	for _, favorite := range favorites {
		ids[favorite.CardID] = true
	}

	return ids, nil
}

// IsCardFavorite reports whether a player favorited a card.
func (db *DB) IsCardFavorite(ctx context.Context, playerID string, cardID uuid.UUID) (bool, error) {
	_, err := db.CardFavorites.Where(
		ant.Eq(&CardFavorites.PlayerID, playerID),
		ant.Eq(&CardFavorites.CardID, cardID),
	).Single(ctx)
	if IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

// IsSelected reports whether a card is the player's selected card.
func (p *Player) IsSelected(cardID uuid.UUID) bool {
	return p.SelectedCardID != nil && *p.SelectedCardID == cardID
}

// ErrCardUnavailable is what ClaimCard returns when the card is no longer the
// player's, or no longer available.
var ErrCardUnavailable = errors.New("models: card is not yours or not available")

// ClaimCard writes assignments to a card only while it is still the player's
// and available, so a trade accepted since the card was loaded cannot leave
// it owned by one player and listed, auctioned or sent away by another. It
// returns ErrCardUnavailable when nothing matched, and the caller's
// transaction should roll back.
func (db *DB) ClaimCard(ctx context.Context, id uuid.UUID, playerID string, set ...ant.Assignment) error {
	n, err := db.Cards.Where(
		ant.Eq(&Cards.ID, id),
		ant.Eq(&Cards.PlayerID, playerID),
		ant.Eq(&Cards.Available, true),
	).Update(ctx, set...)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCardUnavailable
	}
	return nil
}
