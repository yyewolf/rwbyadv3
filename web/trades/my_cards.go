package trades

import (
	"context"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

// TradeCard is a card of a player's collection as the offer form shows it.
type TradeCard struct {
	*views.Card
	// Available is false for a card that is listed, in use or otherwise
	// busy: it cannot be offered.
	Available bool `json:"available"`
	// InOtherOffer is true when the card is in a pending offer of its owner.
	InOtherOffer bool `json:"inOtherOffer"`
}

func (h *TradeApiHandler) MyCards(ctx context.Context, _ *struct{}) (*api.Output[[]*TradeCard], error) {
	return h.cardsOf(ctx, session.GetSessionFromContext(ctx).PlayerID, views.Self)
}

// cardsOf lists a player's cards with their trade state.
func (h *TradeApiHandler) cardsOf(ctx context.Context, ownerID string, role views.Role) (*api.Output[[]*TradeCard], error) {
	cards, err := h.deps.DB.PlayerCards(ownerID).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch the cards")
	}

	pending, err := h.deps.DB.Trades.Where(
		ant.Eq(&models.Trades.Status, models.TradePending),
		ant.Gt(&models.Trades.ExpiresAt, h.now()),
		ant.Or(
			ant.Eq(&models.Trades.InitiatorID, ownerID),
			ant.Eq(&models.Trades.ReceiverID, ownerID),
		),
	).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch the open offers")
	}
	inOffer := map[string]bool{}
	for _, t := range pending {
		// The owner's cards are the ones on their own side of the row.
		mine := t.ReceiveCards
		if t.InitiatorID == ownerID {
			mine = t.OfferCards
		}
		for _, id := range mine {
			inOffer[id] = true
		}
	}

	out := make([]*TradeCard, 0, len(cards))
	for _, c := range cards {
		out = append(out, &TradeCard{
			Card:         views.CardAs(c, role),
			Available:    c.Available,
			InOtherOffer: inOffer[c.ID.String()],
		})
	}
	return api.OK(out), nil
}
