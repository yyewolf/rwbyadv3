package trades

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/web/views"
)

// OfferView is an offer from one of its players' side: Give is what that
// player hands over, Get is what they receive.
type OfferView struct {
	ID         uuid.UUID          `json:"id"`
	Status     models.TradeStatus `json:"status"`
	ExpiresAt  time.Time          `json:"expiresAt"`
	FailReason string             `json:"failReason,omitempty"`
	You        string             `json:"you" enum:"sender,receiver"`
	Other      OfferPlayer        `json:"other"`
	Give       []*views.Card      `json:"give"`
	Get        []*views.Card      `json:"get"`
	GiveLiens  int64              `json:"giveLiens"`
	GetLiens   int64              `json:"getLiens"`
	Actions    []string           `json:"actions"`
	// NewBadges lists the badges the viewer newly earned by accepting
	// this offer. It is set only in the accept answer: reading the offer
	// never carries it.
	NewBadges []views.BadgeView `json:"newBadges,omitempty"`
}

// OfferPlayer is the other player of an offer.
type OfferPlayer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// offerViews shapes offers for the viewer. Cards and names load in one query
// each for the whole list.
func (h *TradeApiHandler) offerViews(ctx context.Context, viewerID string, ts []*models.Trade) ([]*OfferView, error) {
	var cardIDs []uuid.UUID
	var playerIDs []string
	for _, t := range ts {
		for _, s := range append(append([]string{}, t.OfferCards...), t.ReceiveCards...) {
			if id, err := uuid.Parse(s); err == nil {
				cardIDs = append(cardIDs, id)
			}
		}
		playerIDs = append(playerIDs, otherID(t, viewerID))
	}

	cards := map[uuid.UUID]*models.Card{}
	if len(cardIDs) > 0 {
		found, err := h.deps.DB.Cards.Where(ant.In(&models.Cards.ID, cardIDs...)).
			IncludeOne(&models.Cards.Type).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range found {
			cards[c.ID] = c
		}
	}
	names := map[string]string{}
	if len(playerIDs) > 0 {
		found, err := h.deps.DB.Players.Where(ant.In(&models.Players.ID, playerIDs...)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			names[p.ID] = p.Username
		}
	}

	pick := func(ids []string, role views.Role) []*views.Card {
		out := make([]*views.Card, 0, len(ids))
		for _, s := range ids {
			id, err := uuid.Parse(s)
			if err != nil {
				continue
			}
			if c := cards[id]; c != nil {
				out = append(out, views.CardAs(c, role))
			}
		}
		return out
	}

	now := h.now()
	out := make([]*OfferView, 0, len(ts))
	for _, t := range ts {
		v := &OfferView{
			ID:        t.ID,
			Status:    statusAt(t, now),
			ExpiresAt: t.ExpiresAt,
			Other:     OfferPlayer{ID: otherID(t, viewerID), Name: names[otherID(t, viewerID)]},
			Actions:   []string{},
		}
		if t.FailReason != nil {
			v.FailReason = *t.FailReason
		}
		sender := t.InitiatorID == viewerID
		if sender {
			v.You = "sender"
			v.Give, v.Get = pick(t.OfferCards, views.Self), pick(t.ReceiveCards, views.Public)
			v.GiveLiens, v.GetLiens = t.OfferLiens, t.ReceiveLiens
		} else {
			v.You = "receiver"
			v.Give, v.Get = pick(t.ReceiveCards, views.Self), pick(t.OfferCards, views.Public)
			v.GiveLiens, v.GetLiens = t.ReceiveLiens, t.OfferLiens
		}
		if trades.IsOpen(t, now) {
			if sender {
				v.Actions = []string{"cancel"}
			} else {
				v.Actions = []string{"accept", "decline", "counter"}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func otherID(t *models.Trade, viewerID string) string {
	if t.InitiatorID == viewerID {
		return t.ReceiverID
	}
	return t.InitiatorID
}

// statusAt is the status of an offer at now: a pending one past its expiry
// counts as expired.
func statusAt(t *models.Trade, now time.Time) models.TradeStatus {
	if t.Status == models.TradePending && !now.Before(t.ExpiresAt) {
		return models.TradeExpired
	}
	return t.Status
}
