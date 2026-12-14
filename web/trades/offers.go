package trades

import (
	"context"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

// historySize is how many closed offers the inbox remembers.
const historySize = 20

// InboxView is a player's offers: the open ones in each direction and the
// last closed ones.
type InboxView struct {
	Received []*OfferView `json:"received"`
	Sent     []*OfferView `json:"sent"`
	History  []*OfferView `json:"history"`
	// Liens is the viewer's spendable balance, for the offer form.
	Liens int64 `json:"liens"`
}

// IntentView is where the Activity should land.
type IntentView struct {
	TargetID string `json:"targetId,omitempty"`
	// TargetName is the target's name, set with TargetID.
	TargetName string     `json:"targetName,omitempty"`
	TradeID    *uuid.UUID `json:"tradeId,omitempty"`
	Inbox      bool       `json:"inbox,omitempty"`
}

// LaunchInput names the Activity instance asking where to land.
type LaunchInput struct {
	Instance string `query:"instance" maxLength:"64"`
}

type IntentOutput struct {
	Intent *IntentView `json:"intent"`
}

func (h *TradeApiHandler) Inbox(ctx context.Context, _ *struct{}) (*api.Output[*InboxView], error) {
	me := session.GetSessionFromContext(ctx).PlayerID
	now := h.now()

	open := []ant.Cond{
		ant.Eq(&models.Trades.Status, models.TradePending),
		ant.Gt(&models.Trades.ExpiresAt, now),
	}
	received, err := h.deps.DB.Trades.
		Where(append(open, ant.Eq(&models.Trades.ReceiverID, me))...).
		OrderByDesc(&models.Trades.CreatedAt).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch your offers")
	}
	sent, err := h.deps.DB.Trades.
		Where(append(open, ant.Eq(&models.Trades.InitiatorID, me))...).
		OrderByDesc(&models.Trades.CreatedAt).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch your offers")
	}
	// Closed: anything not pending, or pending but past its expiry.
	history, err := h.deps.DB.Trades.Where(
		ant.Or(ant.Eq(&models.Trades.InitiatorID, me), ant.Eq(&models.Trades.ReceiverID, me)),
		ant.Or(
			ant.Ne(&models.Trades.Status, models.TradePending),
			ant.Lte(&models.Trades.ExpiresAt, now),
		),
	).OrderByDesc(&models.Trades.UpdatedAt).Limit(historySize).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch your offers")
	}

	// One load for all three lists.
	all := append(append(append([]*models.Trade{}, received...), sent...), history...)
	vs, err := h.offerViews(ctx, me, all)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to show your offers")
	}
	ps, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, me)).All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch your balance")
	}
	var liens int64
	if len(ps) > 0 {
		liens = ps[0].AvailableBalance()
	}
	return api.OK(&InboxView{
		Liens:    liens,
		Received: vs[:len(received)],
		Sent:     vs[len(received) : len(received)+len(sent)],
		History:  vs[len(received)+len(sent):],
	}), nil
}

// Intent says where the Activity should land when a /trade or an offer DM
// launched this instance, once.
func (h *TradeApiHandler) Intent(ctx context.Context, in *LaunchInput) (*api.Output[IntentOutput], error) {
	me := session.GetSessionFromContext(ctx).PlayerID

	intent, err := h.deps.DB.TakeLaunch(ctx, in.Instance, me, models.LaunchTrade)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to read where to land")
	}
	if intent == nil {
		return api.OK(IntentOutput{}), nil
	}

	switch {
	case intent.TradeID != nil:
		return api.OK(IntentOutput{&IntentView{TradeID: intent.TradeID}}), nil
	case intent.TargetID != nil:
		// An open offer with them is answered, not duplicated.
		pair, err := h.deps.Trades.Pending(ctx, me, *intent.TargetID)
		if err != nil {
			return nil, HandleErrorJson(err, "Failed to look for an open offer")
		}
		if pair != nil {
			return api.OK(IntentOutput{&IntentView{TradeID: &pair.ID}}), nil
		}
		name := ""
		if ps, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, *intent.TargetID)).All(ctx); err == nil && len(ps) > 0 {
			name = ps[0].Username
		}
		return api.OK(IntentOutput{&IntentView{TargetID: *intent.TargetID, TargetName: name}}), nil
	}
	return api.OK(IntentOutput{&IntentView{Inbox: true}}), nil
}

// offerOut is the viewer's view of one offer.
func (h *TradeApiHandler) offerOut(ctx context.Context, viewerID string, id uuid.UUID) (*api.Output[*OfferView], error) {
	v, err := h.offerView(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}
	return api.OK(v), nil
}

// offerView is the viewer's view of one offer, without the output wrap.
func (h *TradeApiHandler) offerView(ctx context.Context, viewerID string, id uuid.UUID) (*OfferView, error) {
	t, err := h.deps.Trades.Get(ctx, id)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, api.NotFound("That offer does not exist.")
		}
		return nil, HandleErrorJson(err, "Failed to fetch the offer")
	}
	// Only its two players may see an offer: the DM button opens it for
	// whoever clicks.
	if t.InitiatorID != viewerID && t.ReceiverID != viewerID {
		return nil, api.Forbidden("This offer is not yours to act on.")
	}
	vs, err := h.offerViews(ctx, viewerID, []*models.Trade{t})
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to show the offer")
	}
	return vs[0], nil
}

func parseOfferID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.UUID{}, api.NotFound("That offer does not exist.")
	}
	return id, nil
}

func (h *TradeApiHandler) GetOffer(ctx context.Context, in *OfferInput) (*api.Output[*OfferView], error) {
	id, err := parseOfferID(in.ID)
	if err != nil {
		return nil, err
	}
	return h.offerOut(ctx, session.GetSessionFromContext(ctx).PlayerID, id)
}

// act runs one of the service's answers to an offer and shows the result.
func (h *TradeApiHandler) act(ctx context.Context, rawID string, do func(ctx context.Context, id uuid.UUID, me string) error) (*api.Output[*OfferView], error) {
	me := session.GetSessionFromContext(ctx).PlayerID
	id, err := parseOfferID(rawID)
	if err != nil {
		return nil, err
	}
	if err := do(ctx, id, me); err != nil {
		return nil, tradeError(err, "Failed to answer the offer")
	}
	return h.offerOut(ctx, me, id)
}

// Accept swaps the offer and reports the badges the viewer newly earned
// by taking their side; the other player's are awarded silently.
func (h *TradeApiHandler) Accept(ctx context.Context, in *OfferInput) (*api.Output[*OfferView], error) {
	me := session.GetSessionFromContext(ctx).PlayerID
	id, err := parseOfferID(in.ID)
	if err != nil {
		return nil, err
	}
	_, newBadges, err := h.deps.Trades.Accept(ctx, id, me)
	if err != nil {
		return nil, tradeError(err, "Failed to answer the offer")
	}
	v, err := h.offerView(ctx, me, id)
	if err != nil {
		return nil, err
	}
	v.NewBadges = views.BadgesAs(newBadges)
	return api.OK(v), nil
}

func (h *TradeApiHandler) Decline(ctx context.Context, in *OfferInput) (*api.Output[*OfferView], error) {
	return h.act(ctx, in.ID, func(ctx context.Context, id uuid.UUID, me string) error {
		_, err := h.deps.Trades.Decline(ctx, id, me)
		return err
	})
}

func (h *TradeApiHandler) Cancel(ctx context.Context, in *OfferInput) (*api.Output[*OfferView], error) {
	return h.act(ctx, in.ID, func(ctx context.Context, id uuid.UUID, me string) error {
		_, err := h.deps.Trades.Cancel(ctx, id, me)
		return err
	})
}

// Counter answers an offer with another one; the answer is the new offer.
func (h *TradeApiHandler) Counter(ctx context.Context, in *CounterInput) (*api.Output[*OfferView], error) {
	me := session.GetSessionFromContext(ctx).PlayerID
	id, err := parseOfferID(in.ID)
	if err != nil {
		return nil, err
	}
	offer, err := in.Body.offer()
	if err != nil {
		return nil, err
	}
	created, err := h.deps.Trades.Counter(ctx, id, me, offer)
	if err != nil {
		return nil, tradeError(err, "Failed to counter the offer")
	}
	return h.offerOut(ctx, me, created.ID)
}
