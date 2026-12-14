package trades

import (
	"context"
	"errors"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// senderBroke is what the accept transaction returns when the offer's own
// side no longer holds. It rolls everything back; the offer is then marked
// failed outside the transaction.
type senderBroke struct {
	err    error
	reason string
}

func (e *senderBroke) Error() string { return e.err.Error() }
func (e *senderBroke) Unwrap() error { return e.err }

// Accept makes the swap. Everything is checked again under locks on the
// offer, both players and the cards, then moved in one transaction. A problem
// on the accepter's side leaves the offer pending; a problem on the sender's
// side fails it.
func (s *Service) Accept(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error) {
	var trade *models.Trade
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		t, err := s.lockOpen(ctx, tx, tradeID)
		if err != nil {
			return err
		}
		if t.ReceiverID != playerID {
			return ErrNotYours
		}
		trade = t
		return s.swap(ctx, tx, t)
	})

	var broke *senderBroke
	if errors.As(err, &broke) {
		s.fail(ctx, tradeID, broke)
		return nil, broke.err
	}
	if err != nil {
		return nil, err
	}
	s.closed(ctx, trade)
	return trade, nil
}

// swap runs inside the accept transaction, with the offer row locked.
func (s *Service) swap(ctx context.Context, tx *models.DB, t *models.Trade) error {
	locked, err := lockPlayers(ctx, tx, t.InitiatorID, t.ReceiverID)
	if err != nil {
		return err
	}
	sender, receiver := locked[t.InitiatorID], locked[t.ReceiverID]

	// OfferCards leave the sender, ReceiveCards leave the receiver.
	fromSender, err := parseIDs(t.OfferCards)
	if err != nil {
		return err
	}
	fromReceiver, err := parseIDs(t.ReceiveCards)
	if err != nil {
		return err
	}

	// The cards are locked in id order: a listing or another trade touching
	// them waits, and cannot flip Available under the checks below.
	all := append(append([]uuid.UUID{}, fromSender...), fromReceiver...)
	if len(all) > 0 {
		if _, err := tx.Cards.Where(ant.In(&models.Cards.ID, all...)).OrderBy(&models.Cards.ID).ForUpdate().All(ctx); err != nil {
			return err
		}
	}

	// The accepter's own side first: if it fails the offer stays open.
	if err := checkCards(ctx, tx, fromReceiver, receiver.ID, ErrNotYourCard); err != nil {
		return err
	}
	if t.ReceiveLiens > receiver.AvailableBalance() {
		return ErrNotEnoughLiens
	}
	if err := s.checkSlots(ctx, tx, receiver, len(fromReceiver), len(fromSender), ErrYourSlots); err != nil {
		return err
	}

	// Then the sender's: if it fails the offer is dead.
	if err := checkCards(ctx, tx, fromSender, sender.ID, ErrTheirCard); err != nil {
		return &senderBroke{err: err, reason: "A card they offered is no longer available."}
	}
	if t.OfferLiens > sender.AvailableBalance() {
		return &senderBroke{err: ErrTheirLiens, reason: "They no longer have enough Liens."}
	}
	if err := s.checkSlots(ctx, tx, sender, len(fromSender), len(fromReceiver), ErrTheirSlots); err != nil {
		return &senderBroke{err: err, reason: "They no longer have enough free backpack slots."}
	}

	if err := moveCards(ctx, tx, fromSender, receiver.ID); err != nil {
		return err
	}
	if err := moveCards(ctx, tx, fromReceiver, sender.ID); err != nil {
		return err
	}
	if err := clearSelected(ctx, tx, sender, fromSender); err != nil {
		return err
	}
	if err := clearSelected(ctx, tx, receiver, fromReceiver); err != nil {
		return err
	}

	if err := moveLiens(ctx, tx, sender.ID, receiver.ID, t.OfferLiens); err != nil {
		return err
	}
	if err := moveLiens(ctx, tx, receiver.ID, sender.ID, t.ReceiveLiens); err != nil {
		return err
	}

	return s.finish(ctx, tx, t, models.TradeAccepted)
}

// checkSlots makes sure p has room after giving out cards and taking in. A
// player over the limit may still trade as long as they do not end up with
// more cards than they started with.
func (s *Service) checkSlots(ctx context.Context, tx *models.DB, p *models.Player, out, in int, wrong error) error {
	if in <= out {
		return nil
	}
	cards, err := tx.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Count(ctx)
	if err != nil {
		return err
	}
	free := p.MaxSlots(s.BackpackSize) - cards - p.BackpackReservedSlots
	if free+int64(out)-int64(in) < 0 {
		return wrong
	}
	return nil
}

func moveCards(ctx context.Context, tx *models.DB, ids []uuid.UUID, to string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Cards.Where(ant.In(&models.Cards.ID, ids...)).Update(ctx,
		ant.Set(&models.Cards.PlayerID, to),
		ant.Set(&models.Cards.Available, true),
		ant.Set(&models.Cards.Metadata, models.CardMetadata{Location: "inventory"}),
	)
	return err
}

// clearSelected stops p's selected card from pointing at a card they just
// gave away.
func clearSelected(ctx context.Context, tx *models.DB, p *models.Player, gone []uuid.UUID) error {
	for _, id := range gone {
		if p.IsSelected(id) {
			return tx.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, (*uuid.UUID)(nil)))
		}
	}
	return nil
}

func moveLiens(ctx context.Context, tx *models.DB, from, to string, amount int64) error {
	if amount == 0 {
		return nil
	}
	if err := tx.UpdatePlayer(ctx, from, ant.Dec(&models.Players.Liens, amount)); err != nil {
		return err
	}
	return tx.UpdatePlayer(ctx, to, ant.Inc(&models.Players.Liens, amount))
}

// fail marks an offer whose sender side broke, after the transfer rolled
// back, and tells the players. It does nothing if someone closed the offer
// in the meantime.
func (s *Service) fail(ctx context.Context, id uuid.UUID, broke *senderBroke) {
	now := s.now()
	n, err := s.DB.Trades.Where(
		ant.Eq(&models.Trades.ID, id),
		ant.Eq(&models.Trades.Status, models.TradePending),
	).Update(ctx,
		ant.Set(&models.Trades.Status, models.TradeFailed),
		ant.Set(&models.Trades.ClosedAt, &now),
		ant.Set(&models.Trades.FailReason, &broke.reason),
	)
	if err != nil || n == 0 {
		return
	}
	if t, err := s.DB.Trades.Find(ctx, id); err == nil {
		s.closed(ctx, t)
	}
}

func parseIDs(in []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(in))
	for i, s := range in {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}
