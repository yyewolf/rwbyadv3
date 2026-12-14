package models

import (
	"context"
	"slices"
	"time"

	"github.com/skudra-go/ant"
)

// LaunchLifetime is how long a launch row is kept. An Activity loads within
// seconds of its launch, and a box launch announces pulls for the session
// that follows: a day covers both, and the purge drops what is older.
const LaunchLifetime = 24 * time.Hour

// RecordLaunch stores where a launch should land in its Activity instance.
// A later launch of the same player in the same instance replaces it,
// landing and all: Discord put the player back in a running instance.
func (db *DB) RecordLaunch(ctx context.Context, l *ActivityLaunch) error {
	_, err := db.ActivityLaunches.Upsert(ctx, l,
		ant.OnConflict(&ActivityLaunches.InstanceID).And(ant.F(&ActivityLaunches.PlayerID)))
	return err
}

// TakeLaunch claims the landing of the player's launch in the instance: it
// returns the launch once, the first time the Activity asks for one of its
// kinds, and nil after that, for other kinds, or when no launch was
// recorded. The row stays, so a box launch can still name its announcement
// channel.
func (db *DB) TakeLaunch(ctx context.Context, instanceID, playerID string, kinds ...string) (*ActivityLaunch, error) {
	var taken *ActivityLaunch
	err := db.Tx(ctx, func(tx *DB) error {
		taken = nil

		// The lock decides who landed when two takes race.
		l, err := tx.ActivityLaunches.
			Where(
				ant.Eq(&ActivityLaunches.InstanceID, instanceID),
				ant.Eq(&ActivityLaunches.PlayerID, playerID),
			).
			ForUpdate().
			First(ctx)
		if IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if l.Landed || !slices.Contains(kinds, l.Kind) {
			return nil
		}

		if _, err := tx.ActivityLaunches.
			Where(
				ant.Eq(&ActivityLaunches.InstanceID, instanceID),
				ant.Eq(&ActivityLaunches.PlayerID, playerID),
			).
			Update(ctx, ant.Set(&ActivityLaunches.Landed, true)); err != nil {
			return err
		}
		l.Landed = true
		taken = l
		return nil
	})
	return taken, err
}

// BoxAnnounceChannel returns the channel a pull should be announced in: the
// channel of the player's /open launch in the instance, or "" when the
// Activity was not launched by /open or the launch ran in a DM.
func (db *DB) BoxAnnounceChannel(ctx context.Context, instanceID, playerID string) (string, error) {
	l, err := db.ActivityLaunches.
		Where(
			ant.Eq(&ActivityLaunches.InstanceID, instanceID),
			ant.Eq(&ActivityLaunches.PlayerID, playerID),
		).
		First(ctx)
	if IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if l.Kind != LaunchBoxes {
		return "", nil
	}
	return l.ChannelID, nil
}

// PurgeLaunches deletes the launches recorded before cutoff.
func (db *DB) PurgeLaunches(ctx context.Context, cutoff time.Time) (int64, error) {
	return db.ActivityLaunches.
		Where(ant.Lt(&ActivityLaunches.CreatedAt, cutoff)).
		Delete(ctx)
}
