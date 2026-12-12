package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/sse"
	"github.com/yyewolf/rwbyadv3/web/views"
)

// prepareEvent renders items and wraps them in an event. The caller reads
// items under the guard of their mutex.
func prepareEvent[T, V any](items []T, render func([]T) []V, event string, errMsg string) *sse.Event {
	rendered := render(items)

	if len(rendered) == 0 {
		return &sse.Event{
			Data:  []byte("[]"),
			Event: []byte(event),
		}
	}

	data, err := json.Marshal(rendered)
	if err != nil {
		return &sse.Event{
			Data:  []byte(errMsg),
			Event: []byte("error"),
		}
	}

	return &sse.Event{
		Data:  data,
		Event: []byte(event),
	}
}

func (h *MarketApiHandler) PrepareLatestListings() *sse.Event {
	h.mu.Lock()
	items := h.latestListings
	h.mu.Unlock()

	return prepareEvent(items, func(items []*models.Listing) []*views.Listing {
		return views.ListingsAs(items, views.Public)
	}, "latest_listings", "error preparing latest listings")
}

func (h *MarketApiHandler) PrepareLatestAuctions() *sse.Event {
	h.mu.Lock()
	items := h.latestAuctions
	h.mu.Unlock()

	return prepareEvent(items, func(items []*models.Auction) []*views.Auction {
		return views.AuctionsAs(items, views.Public)
	}, "latest_auctions", "error preparing latest auctions")
}

func (h *MarketApiHandler) send(prepare func() *sse.Event) error {
	evt := prepare()
	if evt == nil {
		return errors.New("failed to prepare event")
	}

	h.listeners.Broadcast(evt)
	return nil
}

func (h *MarketApiHandler) SendLatestListings() error {
	return h.send(h.PrepareLatestListings)
}

func (h *MarketApiHandler) SendLatestAuctions() error {
	return h.send(h.PrepareLatestAuctions)
}

func (h *MarketApiHandler) SSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Transfer-Encoding", "chunked")

	listenerID := uuid.New().String()
	h.listeners.AddNewListener(listenerID, w)

	// ping from time to time to keep the connection alive
	go func() {
		ping := func() {
			evt := &sse.Event{
				Data:  []byte("ping"),
				Event: []byte("ping"),
			}
			if err := evt.MarshalTo(w); err != nil {
				h.listeners.RemoveListener(listenerID)
				return
			}
			_ = http.NewResponseController(w).Flush()
		}

		time.Sleep(100 * time.Millisecond) // Give some time for the client to set up the connection
		evt := h.PrepareLatestListings()
		if evt != nil {
			if err := evt.MarshalTo(w); err != nil {
				h.listeners.RemoveListener(listenerID)
				return
			}
			_ = http.NewResponseController(w).Flush()
		}
		evt = h.PrepareLatestAuctions()
		if evt != nil {
			if err := evt.MarshalTo(w); err != nil {
				h.listeners.RemoveListener(listenerID)
				return
			}
			_ = http.NewResponseController(w).Flush()
		}

		ping()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ping()
			case <-r.Context().Done():
				return
			}
		}
	}()

	<-r.Context().Done()
	h.listeners.RemoveListener(listenerID)
}
