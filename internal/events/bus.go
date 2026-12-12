// Package events is an in-process publish/subscribe bus. It replaces the
// RabbitMQ exchange the bot used to fan market events out to the web
// listeners, which is enough while the bot runs as a single replica.
package events

import (
	"sync"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

type Key string

const (
	NewListing    Key = "new_listing"
	RemoveListing Key = "remove_listing"

	NewAuction    Key = "new_auction"
	UpdateAuction Key = "update_auction"
	RemoveAuction Key = "remove_auction"
	BidAuction    Key = "bid_auction"
)

// Handler receives the id of the entity the event is about.
type Handler func(id uuid.UUID) error

type Bus struct {
	mu       sync.RWMutex
	handlers map[Key][]Handler
}

func New() *Bus {
	return &Bus{handlers: map[Key][]Handler{}}
}

// On registers a handler for an event key.
func (b *Bus) On(key Key, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.handlers[key] = append(b.handlers[key], h)
}

// Send delivers an event to every handler of its key, each in its own
// goroutine, so the caller never waits on a slow listener.
func (b *Bus) Send(key Key, id uuid.UUID) {
	b.mu.RLock()
	handlers := b.handlers[key]
	b.mu.RUnlock()

	for _, h := range handlers {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logrus.WithField("event", key).WithField("panic", r).Error("event handler panicked")
				}
			}()

			if err := h(id); err != nil {
				logrus.WithField("event", key).WithField("id", id).WithError(err).Error("event handler failed")
			}
		}()
	}
}
