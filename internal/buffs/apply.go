package buffs

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
)

var (
	// ErrCardUnavailable is returned when the card is not owned by the
	// player, not available or sits in an open trade.
	ErrCardUnavailable = errors.New("This card can't be buffed right now.")
	// ErrMaxBuffs is returned when the card already carries the cap.
	ErrMaxBuffs = errors.New("This card is fully buffed.")
	// ErrStale is returned when the card's buff count moved since the
	// view was drawn, so the confirm button was about to pay the wrong
	// price. Nothing is charged; the player looks again.
	ErrStale = errors.New("This card changed, look again before buffing.")
	// ErrNotEnoughDust is returned when the player cannot pay the price.
	ErrNotEnoughDust = errors.New("You don't have enough Dust crystals.")
)

// Result is what one apply did. Card carries the new buff count for the
// reply, Price is the Dust taken and Dust is the player's balance after.
type Result struct {
	Card  *models.Card
	Price int64
	Dust  int64
}

// Apply buffs a card once: it takes the price of the card's next buff out
// of the player's Dust and adds the buff, all in one transaction, so a
// double press or a race resolves into exactly one buff and one spend.
// expectedBuffs is the count the confirm view was drawn at: when the card
// has moved past it, nothing is charged and ErrStale says so.
//
// The checks run in the order the player reads them: is the card buffable
// at all, is it at its cap, is the view stale, can they pay.
func Apply(ctx context.Context, db *models.DB, playerID string, cardID uuid.UUID, expectedBuffs int) (*Result, error) {
	var res *Result
	err := db.Tx(ctx, func(tx *models.DB) error {
		// The player row lock serialises two concurrent applies: the
		// second one re-reads after the first commits and sees the new
		// balance.
		p, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		card, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, cardID)).
			ForUpdate().
			Single(ctx)
		if models.IsNotFound(err) || (err == nil && (card.PlayerID != playerID || !card.Available)) {
			return ErrCardUnavailable
		}
		if err != nil {
			return err
		}

		inTrade, err := trades.CardInOpenTrade(ctx, tx, playerID, cardID, time.Now())
		if err != nil {
			return err
		}
		if inTrade {
			return ErrCardUnavailable
		}

		if card.Buffs >= MaxBuffs {
			return ErrMaxBuffs
		}
		if card.Buffs != expectedBuffs {
			return ErrStale
		}

		price, ok := Cost(card.Buffs)
		if !ok {
			return ErrMaxBuffs
		}

		spent, err := ledger.SpendDust(ctx, tx, playerID, price, ledger.SourceBuff, ledger.WithCard(cardID))
		if err != nil {
			return err
		}
		if !spent {
			return ErrNotEnoughDust
		}

		before := card.Buffs
		card.Buffs = before + 1
		if _, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, cardID)).
			Update(ctx, ant.Inc(&models.Cards.Buffs, 1)); err != nil {
			return err
		}

		// The buff is recorded in the same transaction: the counts around
		// the change and the price. The money itself is the dust.change
		// row SpendDust wrote.
		ev := ledger.Event{
			Kind:     ledger.KindCardBuffed,
			Source:   ledger.SourceBuff,
			PlayerID: playerID,
			Data: map[string]any{
				"buffs_before": before,
				"buffs_after":  card.Buffs,
				"price":        price,
			},
		}
		ledger.WithCard(cardID)(&ev)
		if err := ledger.Record(ctx, tx, ev); err != nil {
			return err
		}

		// The row was locked at the read, so the balance minus the price
		// is the balance the player walks away with.
		res = &Result{Card: card, Price: price, Dust: p.Dust - price}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
