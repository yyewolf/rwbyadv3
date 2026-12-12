package api

import (
	"github.com/google/uuid"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

func (h *MarketApiHandler) OnAddListing(uuid.UUID) error {
	h.ReloadListings()
	return h.SendLatestListings()
}

func (h *MarketApiHandler) OnRemoveListing(id uuid.UUID) error {
	h.listeners.Broadcast(&utils.Event{
		Event: []byte("listing_remove"),
		Data:  []byte(id.String()),
	})

	if !h.hasLatestListing(id) {
		return nil
	}

	h.ReloadListings()
	return h.SendLatestListings()
}

func (h *MarketApiHandler) hasLatestListing(id uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, l := range h.latestListings {
		if l.ID == id {
			return true
		}
	}
	return false
}
