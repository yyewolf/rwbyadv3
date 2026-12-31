package market

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// List puts a card up for sale at a fixed price.
func (s *Service) List(ctx context.Context, seller *models.Player, card *models.Card, price int64) (*models.Listing, error) {
	listing := &models.Listing{PlayerID: seller.ID, CardID: card.ID, Price: price}

	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		if err := tx.Listings.Insert(ctx, listing); err != nil {
			return err
		}

		// The listing is recorded in the same transaction: the price, the
		// card and its rarity are in the data, so the market's history
		// needs no listings lookup.
		if err := ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindListingCreated,
			Source:   ledger.SourceMarket,
			PlayerID: seller.ID,
			RefID:    listing.ID.String(),
			Data: map[string]any{
				"price":  listing.Price,
				"type":   card.CardType,
				"rarity": card.Rarity,
			},
		}); err != nil {
			return err
		}

		return putUp(ctx, tx, seller, card, inListings)
	})
	if err != nil {
		return nil, err
	}

	s.deps.Events.Send(events.NewListing, listing.ID)
	return listing, nil
}

// claim deletes a listing, so that only one buyer, or the seller taking the
// card back, gets it.
func claim(ctx context.Context, tx *models.DB, listing *models.Listing) error {
	n, err := tx.Listings.Where(ant.Eq(&models.Listings.ID, listing.ID)).Delete(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrListingGone
	}
	return nil
}

// Unlist takes a listing, loaded with its card, off the market and gives the
// card back to its seller. also, when given, runs in the same transaction: an
// admin's removal records itself there.
func (s *Service) Unlist(ctx context.Context, listing *models.Listing, also ...func(tx *models.DB) error) error {
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		if err := claim(ctx, tx, listing); err != nil {
			return err
		}
		if err := handOver(ctx, tx, listing.Card, listing.PlayerID); err != nil {
			return err
		}
		for _, f := range also {
			if err := f(tx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.deps.Events.Send(events.RemoveListing, listing.ID)
	return nil
}

// Buy sells a listing to buyer and tells both sides.
func (s *Service) Buy(ctx context.Context, buyer *models.Player, listingID uuid.UUID) error {
	listing, err := s.Listings().Where(ant.Eq(&models.Listings.ID, listingID)).Single(ctx)
	if models.IsNotFound(err) {
		return ErrListingGone
	}
	if err != nil {
		return err
	}
	if listing.PlayerID == buyer.ID {
		return ErrOwnSale
	}
	seller := listing.OwnedBy
	fee := listing.Price - SellerShare(listing.Price)

	err = s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		if err := claim(ctx, tx, listing); err != nil {
			return err
		}
		if err := s.lockBuyer(ctx, tx, buyer.ID, listing.Price); err != nil {
			return err
		}

		// The sale goes through the ledger: the buyer pays the price, the
		// seller keeps it less the market's fee, and every side is recorded
		// under the listing's ref. The buyer's funds were checked above and
		// the transfer itself does not check them.
		ref := ledger.WithRef(listing.ID.String())
		if err := ledger.Transfer(ctx, tx, buyer.ID, seller.ID, listing.Price, ledger.SourceMarket, ref); err != nil {
			return err
		}
		if fee != 0 {
			if err := ledger.Liens(ctx, tx, seller.ID, -fee, ledger.SourceMarket, ref); err != nil {
				return err
			}
		}

		if err := handOver(ctx, tx, listing.Card, buyer.ID); err != nil {
			return err
		}

		// The sale's own rows: the card's move to the buyer, and one
		// listing.sold per side naming the other, each carrying the price
		// and the market's fee. The deltas stay zero here: the money is in
		// the liens.change rows above.
		sold := map[string]any{
			"price":     listing.Price,
			"fee":       fee,
			"card_type": listing.Card.CardType,
			"rarity":    listing.Card.Rarity,
		}
		if err := ledger.Record(ctx, tx,
			ledger.Event{
				Kind:          ledger.KindCardMoved,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer.ID,
				OtherPlayerID: seller.ID,
				CardID:        &listing.CardID,
				RefID:         listing.ID.String(),
				Data: map[string]any{
					"how":    "market",
					"from":   seller.ID,
					"type":   listing.Card.CardType,
					"rarity": listing.Card.Rarity,
				},
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      seller.ID,
				OtherPlayerID: buyer.ID,
				RefID:         listing.ID.String(),
				Data:          sold,
			},
			ledger.Event{
				Kind:          ledger.KindListingSold,
				Source:        ledger.SourceMarket,
				PlayerID:      buyer.ID,
				OtherPlayerID: seller.ID,
				RefID:         listing.ID.String(),
				Data:          sold,
			},
		); err != nil {
			return err
		}

		// The card is the buyer's: their collection check runs in a
		// savepoint of the purchase transaction, logged and never fatal.
		badges.Collect(ctx, tx, ledger.SourceMarket, buyer.ID, cards.Cards, time.Now())
		return nil
	})
	if err != nil {
		return err
	}

	s.deps.Events.Send(events.RemoveListing, listing.ID)

	card := listing.Card.FullString()
	s.tell(buyer, "Listing Purchase", "You have purchased `%s` for **%d** Liens.", card, listing.Price)
	s.tell(seller, "Listing Purchase", "You have sold `%s` for **%d** Liens (tax: **%d** Liens).", card, listing.Price-fee, fee)
	return nil
}

// SellerShare is what a sold listing pays its seller: the price less a
// 13.5 % tax, at least 1 Ⱡ.
func SellerShare(price int64) int64 {
	tax := int64(float64(price) * 0.135)
	return max(price-tax, 1)
}
