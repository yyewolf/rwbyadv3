package trades

import (
	"context"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Decline closes an offer the receiver does not want.
func (s *Service) Decline(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error) {
	return s.close(ctx, tradeID, playerID, models.TradeDeclined, false)
}

// Cancel withdraws an offer its sender no longer wants to make.
func (s *Service) Cancel(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error) {
	return s.close(ctx, tradeID, playerID, models.TradeCancelled, true)
}

// close moves an open offer to a final status. Only the sender may cancel and
// only the receiver may decline.
func (s *Service) close(ctx context.Context, tradeID uuid.UUID, playerID string, status models.TradeStatus, bySender bool) (*models.Trade, error) {
	var trade *models.Trade
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		t, err := s.lockOpen(ctx, tx, tradeID)
		if err != nil {
			return err
		}
		if (bySender && t.InitiatorID != playerID) || (!bySender && t.ReceiverID != playerID) {
			return ErrNotYours
		}
		trade = t
		return s.finish(ctx, tx, t, status)
	})
	if err != nil {
		return nil, err
	}
	s.closed(ctx, trade)
	return trade, nil
}

// Counter answers an offer with another one, in the opposite direction. o is
// from the counterer's view, like Create's. The old offer and the new one
// change together or not at all.
func (s *Service) Counter(ctx context.Context, tradeID uuid.UUID, playerID string, o Offer) (*models.Trade, error) {
	var old, created *models.Trade
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		t, err := s.lockOpen(ctx, tx, tradeID)
		if err != nil {
			return err
		}
		if t.ReceiverID != playerID {
			return ErrNotYours
		}
		old = t

		created, err = createInTx(ctx, tx, s.now(), t.ReceiverID, t.InitiatorID, o, &t.ID)
		if err != nil {
			return err
		}
		return s.finish(ctx, tx, t, models.TradeCountered)
	})
	if err != nil {
		return nil, err
	}
	s.closed(ctx, old)
	if s.Notify != nil {
		s.Notify.Offered(ctx, created)
	}
	return created, nil
}

// lockOpen loads an offer FOR UPDATE and checks it is still open, so two
// actions on the same offer take turns.
func (s *Service) lockOpen(ctx context.Context, tx *models.DB, id uuid.UUID) (*models.Trade, error) {
	t, err := tx.Trades.Where(ant.Eq(&models.Trades.ID, id)).ForUpdate().Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, ErrNotOpen
		}
		return nil, err
	}
	if !IsOpen(t, s.now()) {
		return nil, ErrNotOpen
	}
	return t, nil
}

// finish moves a pending offer to status, and updates t to match. The update
// only matches a pending row, so when another action got there first nothing
// changes and ErrNotOpen rolls the caller back.
func (s *Service) finish(ctx context.Context, tx *models.DB, t *models.Trade, status models.TradeStatus, extra ...ant.Assignment) error {
	now := s.now()
	set := append([]ant.Assignment{
		ant.Set(&models.Trades.Status, status),
		ant.Set(&models.Trades.ClosedAt, &now),
	}, extra...)
	n, err := tx.Trades.Where(
		ant.Eq(&models.Trades.ID, t.ID),
		ant.Eq(&models.Trades.Status, models.TradePending),
	).Update(ctx, set...)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotOpen
	}
	t.Status = status
	t.ClosedAt = &now
	return nil
}

func (s *Service) closed(ctx context.Context, t *models.Trade) {
	if s.Notify != nil {
		s.Notify.Closed(ctx, t)
	}
}
