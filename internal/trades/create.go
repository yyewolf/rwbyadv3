package trades

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Offer is what a sender proposes, from the sender's view: Give is what they
// hand over, Get is what they ask for.
type Offer struct {
	Give, Get           []uuid.UUID
	GiveLiens, GetLiens int64
}

// Notifier tells the players about offers. The Discord implementation lives
// with the commands, so this package does not depend on it.
type Notifier interface {
	Offered(ctx context.Context, t *models.Trade)
	Closed(ctx context.Context, t *models.Trade)
}

// Service creates and answers trade offers.
type Service struct {
	DB           *models.DB
	BackpackSize int
	Now          func() time.Time
	Notify       Notifier
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Create opens an offer from senderID to receiverID. Nothing is locked: the
// cards and liens are checked again when the offer is accepted.
func (s *Service) Create(ctx context.Context, senderID, receiverID string, o Offer) (*models.Trade, error) {
	var trade *models.Trade
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		var err error
		trade, err = createInTx(ctx, tx, s.now(), senderID, receiverID, o, nil)
		return err
	})
	if err != nil {
		return nil, err
	}

	if s.Notify != nil {
		s.Notify.Offered(ctx, trade)
	}
	return trade, nil
}

// createInTx applies the rules of a new offer and inserts it. counterOf is
// the offer being countered, if any: it is the one open offer the pair check
// lets through, and it becomes the new offer's parent.
func createInTx(ctx context.Context, tx *models.DB, now time.Time, senderID, receiverID string, o Offer, counterOf *uuid.UUID) (*models.Trade, error) {
	switch {
	case senderID == receiverID:
		return nil, ErrSelfTrade
	case o.GiveLiens < 0 || o.GetLiens < 0:
		return nil, ErrNegativeLiens
	case len(o.Give) == 0 && len(o.Get) == 0 && o.GiveLiens == 0 && o.GetLiens == 0:
		return nil, ErrEmptyOffer
	}

	give, get := dedupe(o.Give), dedupe(o.Get)
	if len(give) > MaxCardsPerSide || len(get) > MaxCardsPerSide {
		return nil, ErrTooManyCards
	}

	// Both rows are locked, lowest id first, so crossing offers queue up
	// instead of deadlocking, and the count and the pair check below see
	// each other's inserts.
	locked, err := lockPlayers(ctx, tx, senderID, receiverID)
	if err != nil {
		return nil, err
	}
	sender := locked[senderID]

	open, err := tx.Trades.Where(
		ant.Eq(&models.Trades.InitiatorID, senderID),
		ant.Eq(&models.Trades.Status, models.TradePending),
		ant.Gt(&models.Trades.ExpiresAt, now),
	).Count(ctx)
	if err != nil {
		return nil, err
	}
	if open >= MaxOpenTrades {
		return nil, ErrTooManyOffers
	}

	pair, err := pendingBetween(ctx, tx, senderID, receiverID, now)
	if err != nil {
		return nil, err
	}
	if pair != nil && (counterOf == nil || pair.ID != *counterOf) {
		return nil, ErrPairOpen
	}

	if err := checkCards(ctx, tx, give, senderID, ErrNotYourCard); err != nil {
		return nil, err
	}
	if err := checkCards(ctx, tx, get, receiverID, ErrTheirCard); err != nil {
		return nil, err
	}
	if o.GiveLiens > sender.AvailableBalance() {
		return nil, ErrNotEnoughLiens
	}

	trade := &models.Trade{
		InitiatorID:  senderID,
		ReceiverID:   receiverID,
		OfferCards:   idStrings(give),
		ReceiveCards: idStrings(get),
		OfferLiens:   o.GiveLiens,
		ReceiveLiens: o.GetLiens,
		Status:       models.TradePending,
		ExpiresAt:    now.Add(OfferLifetime),
		ParentID:     counterOf,
	}
	if err := tx.Trades.Insert(ctx, trade); err != nil {
		return nil, err
	}
	return trade, nil
}

// lockPlayers takes both player rows FOR UPDATE, lowest id first, and
// returns them by id.
func lockPlayers(ctx context.Context, tx *models.DB, a, b string) (map[string]*models.Player, error) {
	ids := []string{a, b}
	if b < a {
		ids[0], ids[1] = ids[1], ids[0]
	}
	locked := map[string]*models.Player{}
	for _, id := range ids {
		p, err := tx.Players.Where(ant.Eq(&models.Players.ID, id)).ForUpdate().Single(ctx)
		if err != nil {
			if models.IsNotFound(err) {
				return nil, ErrNoPlayer
			}
			return nil, err
		}
		locked[id] = p
	}
	return locked, nil
}

// checkCards makes sure every card belongs to owner and can be traded. wrong
// is the error for a card that is missing or someone else's.
func checkCards(ctx context.Context, db *models.DB, ids []uuid.UUID, owner string, wrong error) error {
	if len(ids) == 0 {
		return nil
	}
	cards, err := db.Cards.Where(ant.In(&models.Cards.ID, ids...)).All(ctx)
	if err != nil {
		return err
	}
	if len(cards) != len(ids) {
		return wrong
	}
	for _, c := range cards {
		if c.PlayerID != owner {
			return wrong
		}
	}
	for _, c := range cards {
		if !c.Available {
			return ErrCardBusy
		}
	}
	return nil
}

func dedupe(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func idStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
