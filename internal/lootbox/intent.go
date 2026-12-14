package lootbox

import (
	"context"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// IntentLifetime is how long a "open the loot box Activity" wish lives:
// pulls are announced in its channel until then.
const IntentLifetime = time.Hour

// LandingLifetime is how long the intent may still land the Activity on the
// boxes view. A launch loads within seconds: a landing left over from a /open
// whose Activity never loaded must not hijack a later launch.
const LandingLifetime = 10 * time.Minute

// SetIntent records where the player's next loot box Activity should land:
// the Discord channel /open was run in, so a big pull can be announced
// there. A later intent replaces the earlier one, landing and all, and it
// drops a pending trade intent: the newest launch decides where the
// Activity lands.
func SetIntent(ctx context.Context, db *models.DB, playerID, channelID string, now time.Time) error {
	return db.Tx(ctx, func(tx *models.DB) error {
		if _, err := tx.TradeIntents.
			Where(ant.Eq(&models.TradeIntents.PlayerID, playerID)).
			Delete(ctx); err != nil {
			return err
		}
		_, err := tx.BoxIntents.Upsert(ctx, &models.BoxIntent{
			PlayerID:  playerID,
			ChannelID: channelID,
			Landed:    false,
			CreatedAt: now,
		}, ant.OnConflict(&models.BoxIntents.PlayerID))
		return err
	})
}

// TakeLanding claims the intent's landing: it answers true once per
// intent, when the Activity lands on the boxes view, and only within
// LandingLifetime of the /open. The row is not deleted, so announcements can still read
// its channel until IntentLifetime passes.
func TakeLanding(ctx context.Context, db *models.DB, playerID string, now time.Time) (bool, error) {
	var landed bool
	err := db.Tx(ctx, func(tx *models.DB) error {
		landed = false

		// The lock decides who landed when two takes race.
		intent, err := tx.BoxIntents.
			Where(ant.Eq(&models.BoxIntents.PlayerID, playerID)).
			ForUpdate().
			First(ctx)
		if models.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if intent.Landed || now.Sub(intent.CreatedAt) > LandingLifetime {
			return nil
		}

		if _, err := tx.BoxIntents.
			Where(ant.Eq(&models.BoxIntents.PlayerID, playerID)).
			Update(ctx, ant.Set(&models.BoxIntents.Landed, true)); err != nil {
			return err
		}
		landed = true
		return nil
	})
	return landed, err
}

// AnnounceChannel returns the channel a pull should be announced in, or ""
// when the player holds no intent or it has expired. It does not consume
// the intent, so a landing and later announcements share it.
func AnnounceChannel(ctx context.Context, db *models.DB, playerID string, now time.Time) (string, error) {
	intent, err := db.BoxIntents.
		Where(ant.Eq(&models.BoxIntents.PlayerID, playerID)).
		First(ctx)
	if models.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if now.Sub(intent.CreatedAt) > IntentLifetime {
		return "", nil
	}
	return intent.ChannelID, nil
}
