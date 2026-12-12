package api

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *MarketApiHandler) OnAddAuction(uuid.UUID) error {
	h.ReloadAuctions()
	return h.SendLatestAuctions()
}

func (h *MarketApiHandler) OnRemoveAuction(id uuid.UUID) error {
	h.listeners.Broadcast(&utils.Event{
		Event: []byte("auction_remove"),
		Data:  []byte(id.String()),
	})

	return h.OnUpdateAuction(id)
}

func (h *MarketApiHandler) OnNewBid(id uuid.UUID) error {
	bid, err := h.app.Db().AuctionBids.
		Where(ant.Eq(&models.AuctionBids.ID, id)).
		IncludeOne(&models.AuctionBids.Player).
		Single(context.Background())
	if err != nil {
		return err
	}

	eventData, err := json.Marshal(views.AuctionBidAs(bid, views.Public))
	if err != nil {
		return err
	}

	h.listeners.Broadcast(&utils.Event{
		Event: []byte("auction_bid"),
		Data:  eventData,
	})

	if h.hasLatestAuction(bid.AuctionID) {
		h.ReloadAuctions()
	}

	return nil
}

func (h *MarketApiHandler) OnUpdateAuction(id uuid.UUID) error {
	if !h.hasLatestAuction(id) {
		return nil
	}

	h.ReloadAuctions()
	return h.SendLatestAuctions()
}

func (h *MarketApiHandler) hasLatestAuction(id uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, a := range h.latestAuctions {
		if a.ID == id {
			return true
		}
	}
	return false
}
