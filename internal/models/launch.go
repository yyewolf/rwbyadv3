package models

import (
	"context"

	"github.com/skudra-go/ant"
)

// ClearLaunchIntents forgets where the player's last /trade or /open wanted
// the Activity to land, for a launch that lands from game state instead: a
// dungeon run, a duel, an arena. The newest launch decides where the
// Activity opens, so a pending intent from a launch that never loaded must
// not take it over. The box intent row stays, for its pull announcements.
func (db *DB) ClearLaunchIntents(ctx context.Context, playerID string) error {
	return db.Tx(ctx, func(tx *DB) error {
		if _, err := tx.TradeIntents.
			Where(ant.Eq(&TradeIntents.PlayerID, playerID)).
			Delete(ctx); err != nil {
			return err
		}
		_, err := tx.BoxIntents.
			Where(ant.Eq(&BoxIntents.PlayerID, playerID)).
			Update(ctx, ant.Set(&BoxIntents.Landed, true))
		return err
	})
}
