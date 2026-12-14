package trades

import (
	"context"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// SetIntent records where the player's next trade Activity should land: on
// the target's offer form, on one offer, or on the inbox when both are nil.
// A later intent replaces the earlier one. It also spends a pending /open
// landing, so the Activity cannot open on the boxes instead: the newest
// launch decides where it lands. The box intent row stays, for its pull
// announcements.
func (s *Service) SetIntent(ctx context.Context, playerID string, targetID *string, tradeID *uuid.UUID) error {
	return s.DB.Tx(ctx, func(tx *models.DB) error {
		if _, err := tx.BoxIntents.
			Where(ant.Eq(&models.BoxIntents.PlayerID, playerID)).
			Update(ctx, ant.Set(&models.BoxIntents.Landed, true)); err != nil {
			return err
		}
		_, err := tx.TradeIntents.Upsert(ctx, &models.TradeIntent{
			PlayerID:  playerID,
			TargetID:  targetID,
			TradeID:   tradeID,
			CreatedAt: s.now(),
		}, ant.OnConflict(&models.TradeIntents.PlayerID))
		return err
	})
}

// TakeIntent returns the player's intent and removes it, so it is used once.
// It returns nil when there is none or it is older than IntentLifetime.
func (s *Service) TakeIntent(ctx context.Context, playerID string) (*models.TradeIntent, error) {
	var intent *models.TradeIntent
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		found, err := tx.TradeIntents.Where(ant.Eq(&models.TradeIntents.PlayerID, playerID)).First(ctx)
		if models.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		// The delete decides who got it when two takes race.
		n, err := tx.TradeIntents.Where(ant.Eq(&models.TradeIntents.PlayerID, playerID)).Delete(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if s.now().Sub(found.CreatedAt) > IntentLifetime {
			return nil
		}
		intent = found
		return nil
	})
	return intent, err
}
