package ledger

import (
	"context"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Liens credits or drains the player's wallet by delta and records one
// liens.change event with the same delta, so the supply rule
// SUM(liens_delta) == liens + liens_in_auction stays exact. A zero delta
// does nothing and records nothing.
func Liens(ctx context.Context, tx *models.DB, playerID string, delta int64, src Source, opts ...Opt) error {
	if delta == 0 {
		return nil
	}

	n, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		Update(ctx, ant.Inc(&models.Players.Liens, delta))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	ev := Event{Kind: KindLiensChange, Source: src, PlayerID: playerID, LiensDelta: delta}
	applyOpts(&ev, opts)

	return Record(ctx, tx, ev)
}

// SpendLiens takes price out of the wallet when it covers the price, with
// the conditional update the shop uses: it only touches the row when
// liens >= price. It reports whether the spend happened, and records one
// liens.change event of -price when it did.
func SpendLiens(ctx context.Context, tx *models.DB, playerID string, price int64, src Source, opts ...Opt) (bool, error) {
	if price <= 0 {
		return false, nil
	}

	n, err := tx.Players.
		Where(
			ant.Eq(&models.Players.ID, playerID),
			ant.Gte(&models.Players.Liens, price),
		).
		Update(ctx, ant.Dec(&models.Players.Liens, price))
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}

	ev := Event{Kind: KindLiensChange, Source: src, PlayerID: playerID, LiensDelta: -price}
	applyOpts(&ev, opts)

	return true, Record(ctx, tx, ev)
}

// Dust credits or drains the player's GoldStars by delta and records one
// dust.change event with the same delta. A zero delta does nothing and
// records nothing.
func Dust(ctx context.Context, tx *models.DB, playerID string, delta int64, src Source, opts ...Opt) error {
	if delta == 0 {
		return nil
	}

	n, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		Update(ctx, ant.Inc(&models.Players.GoldStars, delta))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	ev := Event{Kind: KindDustChange, Source: src, PlayerID: playerID, DustDelta: delta}
	applyOpts(&ev, opts)

	return Record(ctx, tx, ev)
}

// SpendDust takes price out of the player's GoldStars when they cover the
// price, with the same conditional update as SpendLiens. It reports whether
// the spend happened, and records one dust.change event of -price when it
// did.
func SpendDust(ctx context.Context, tx *models.DB, playerID string, price int64, src Source, opts ...Opt) (bool, error) {
	if price <= 0 {
		return false, nil
	}

	n, err := tx.Players.
		Where(
			ant.Eq(&models.Players.ID, playerID),
			ant.Gte(&models.Players.GoldStars, price),
		).
		Update(ctx, ant.Dec(&models.Players.GoldStars, price))
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}

	ev := Event{Kind: KindDustChange, Source: src, PlayerID: playerID, DustDelta: -price}
	applyOpts(&ev, opts)

	return true, Record(ctx, tx, ev)
}

// Escrow moves amount between the wallet and LiensInAuction: a positive
// amount bids liens into an auction, a negative amount returns them. The
// player's total does not change, so the liens.escrow event carries a zero
// LiensDelta — an escrow is not a supply change — and the two sides of the
// move in Data{wallet, escrow}.
func Escrow(ctx context.Context, tx *models.DB, playerID string, amount int64, src Source, opts ...Opt) error {
	if amount == 0 {
		return nil
	}

	n, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		Update(ctx,
			ant.Inc(&models.Players.Liens, -amount),
			ant.Inc(&models.Players.LiensInAuction, amount),
		)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	ev := Event{
		Kind: KindLiensEscrow, Source: src, PlayerID: playerID,
		Data: map[string]any{"wallet": -amount, "escrow": amount},
	}
	applyOpts(&ev, opts)

	return Record(ctx, tx, ev)
}

// PayFromEscrow settles an auction: the winner's held bid goes straight to
// the seller. The payer's LiensInAuction drops by amount and the payee's
// wallet rises by it, and both sides record one liens.change row naming the
// other, so each player's sum of deltas follows their balances.
func PayFromEscrow(ctx context.Context, tx *models.DB, payerID, payeeID string, amount int64, src Source, opts ...Opt) error {
	if amount == 0 {
		return nil
	}

	n, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, payerID)).
		Update(ctx, ant.Dec(&models.Players.LiensInAuction, amount))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	n, err = tx.Players.
		Where(ant.Eq(&models.Players.ID, payeeID)).
		Update(ctx, ant.Inc(&models.Players.Liens, amount))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	payer := Event{Kind: KindLiensChange, Source: src, PlayerID: payerID, OtherPlayerID: payeeID, LiensDelta: -amount}
	payee := Event{Kind: KindLiensChange, Source: src, PlayerID: payeeID, OtherPlayerID: payerID, LiensDelta: amount}
	applyOpts(&payer, opts)
	applyOpts(&payee, opts)

	return Record(ctx, tx, payer, payee)
}

// SetLiens overwrites a wallet for preprod checks: it reads the current
// balance in the transaction, writes the new value and records one
// liens.change event of the difference, so the supply rule survives even an
// arbitrary set.
func SetLiens(ctx context.Context, tx *models.DB, playerID string, value int64, src Source) error {
	p, err := tx.Players.Find(ctx, playerID)
	if err != nil {
		return err
	}

	if _, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		Update(ctx, ant.Set(&models.Players.Liens, value)); err != nil {
		return err
	}

	return Record(ctx, tx, Event{
		Kind: KindLiensChange, Source: src, PlayerID: playerID,
		LiensDelta: value - p.Liens,
	})
}

// Transfer moves amount from one wallet to another and records one
// liens.change row per side, each naming the other player, so per-player
// sums are a plain SUM over player_id.
func Transfer(ctx context.Context, tx *models.DB, from, to string, amount int64, src Source, opts ...Opt) error {
	if amount == 0 {
		return nil
	}

	n, err := tx.Players.
		Where(ant.Eq(&models.Players.ID, from)).
		Update(ctx, ant.Dec(&models.Players.Liens, amount))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	n, err = tx.Players.
		Where(ant.Eq(&models.Players.ID, to)).
		Update(ctx, ant.Inc(&models.Players.Liens, amount))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoPlayer
	}

	sent := Event{Kind: KindLiensChange, Source: src, PlayerID: from, OtherPlayerID: to, LiensDelta: -amount}
	received := Event{Kind: KindLiensChange, Source: src, PlayerID: to, OtherPlayerID: from, LiensDelta: amount}
	applyOpts(&sent, opts)
	applyOpts(&received, opts)

	return Record(ctx, tx, sent, received)
}

func applyOpts(ev *Event, opts []Opt) {
	for _, o := range opts {
		o(ev)
	}
}
