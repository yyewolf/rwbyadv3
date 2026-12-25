package models

import (
	"context"

	"github.com/skudra-go/ant"
)

// LockLimits loads a player's daily limits row inside tx and holds it, so
// two rewards paid at once cannot both pass a cap. Players who started
// before limits existed get their row here, with full dungeon runs.
func (db *DB) LockLimits(ctx context.Context, playerID string) (*PlayerLimit, error) {
	held := func() (*PlayerLimit, error) {
		return db.PlayerLimits.
			Where(ant.Eq(&PlayerLimits.PlayerID, playerID)).
			ForUpdate().
			Single(ctx)
	}

	limits, err := held()
	if !IsNotFound(err) {
		return limits, err
	}

	// A concurrent creator may have made the row: keep theirs.
	if _, err := db.PlayerLimits.Upsert(ctx,
		&PlayerLimit{PlayerID: playerID, DungeonsLeft: MaxDungeons},
		ant.OnConflict(&PlayerLimits.PlayerID).DoNothing(),
	); err != nil {
		return nil, err
	}
	return held()
}
