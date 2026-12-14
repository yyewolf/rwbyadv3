package trades

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
)

// OfferBody is what a sender proposes: Give is what they hand over, Get is
// what they ask for.
type OfferBody struct {
	Give      []string `json:"give" required:"false" nullable:"true" doc:"IDs of the cards given away"`
	Get       []string `json:"get" required:"false" nullable:"true" doc:"IDs of the cards asked for"`
	GiveLiens int64    `json:"giveLiens" required:"false" doc:"Liens given away"`
	GetLiens  int64    `json:"getLiens" required:"false" doc:"Liens asked for"`
}

type CreateTradeInput struct {
	PlayerInput
	Body OfferBody
}

type CounterInput struct {
	OfferInput
	Body OfferBody
}

func parseCardIDs(strs []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(strs))
	for _, s := range strs {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, api.BadRequest("That is not a valid card.")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (b OfferBody) offer() (trades.Offer, error) {
	give, err := parseCardIDs(b.Give)
	if err != nil {
		return trades.Offer{}, err
	}
	get, err := parseCardIDs(b.Get)
	if err != nil {
		return trades.Offer{}, err
	}
	return trades.Offer{Give: give, Get: get, GiveLiens: b.GiveLiens, GetLiens: b.GetLiens}, nil
}

// tradeError is err as an API error: the trade rules' own errors show their
// friendly text, anything else is an internal error.
func tradeError(err error, fallback string) error {
	msg := trades.FriendlyError(err)
	switch {
	case msg == "":
		return HandleErrorJson(err, fallback)
	case errors.Is(err, trades.ErrNotOpen):
		return api.NewStatusError(http.StatusConflict, api.ErrorConflict, msg)
	case errors.Is(err, trades.ErrNotYours):
		return api.Forbidden(msg)
	}
	return api.BadRequest(msg)
}

// CreateTrade opens an offer to the player in the path.
func (h *TradeApiHandler) CreateTrade(ctx context.Context, in *CreateTradeInput) (*api.Output[*OfferView], error) {
	me := session.GetSessionFromContext(ctx).PlayerID

	offer, err := in.Body.offer()
	if err != nil {
		return nil, err
	}

	t, err := h.deps.Trades.Create(ctx, me, in.PlayerID, offer)
	if err != nil {
		return nil, tradeError(err, "Failed to create the offer")
	}
	return h.offerOut(ctx, me, t.ID)
}
