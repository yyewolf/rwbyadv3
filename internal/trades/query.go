package trades

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// IsOpen reports whether the offer can still be acted on at now.
func IsOpen(t *models.Trade, now time.Time) bool {
	return t.Status == models.TradePending && now.Before(t.ExpiresAt)
}

// Pending returns the open offer between two players, in either direction,
// or nil when there is none.
func (s *Service) Pending(ctx context.Context, a, b string) (*models.Trade, error) {
	return pendingBetween(ctx, s.DB, a, b, s.now())
}

func pendingBetween(ctx context.Context, db *models.DB, a, b string, now time.Time) (*models.Trade, error) {
	t, err := db.Trades.Where(
		ant.Eq(&models.Trades.Status, models.TradePending),
		ant.Gt(&models.Trades.ExpiresAt, now),
		ant.Or(
			ant.And(ant.Eq(&models.Trades.InitiatorID, a), ant.Eq(&models.Trades.ReceiverID, b)),
			ant.And(ant.Eq(&models.Trades.InitiatorID, b), ant.Eq(&models.Trades.ReceiverID, a)),
		),
	).First(ctx)
	if models.IsNotFound(err) {
		return nil, nil
	}
	return t, err
}

// Get loads an offer by id. A pending offer past its expiry is reported as
// expired.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*models.Trade, error) {
	t, err := s.DB.Trades.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status == models.TradePending && !s.now().Before(t.ExpiresAt) {
		t.Status = models.TradeExpired
	}
	return t, nil
}
