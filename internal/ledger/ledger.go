package ledger

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrNoPlayer reports that the player a balance change was aimed at does not
// exist. The ledger refuses to record a change that would not happen: an
// event for a balance that did not move would break the supply rule.
var ErrNoPlayer = errors.New("ledger: player not found")

// Event is one thing the ledger records. The money helpers fill in the
// deltas; card, box, market and admin events are built at the point of
// change and inserted with Record.
type Event struct {
	Kind Kind
	// Source is the feature the event came from: daily, auction, admin…
	Source Source
	// PlayerID is the player the event is about.
	PlayerID string
	// OtherPlayerID is the counterparty of a trade, a sale, an auction or an
	// admin give; empty means none and is stored as NULL.
	OtherPlayerID string
	// CardID is the card the event is about; nil when there is none.
	CardID *uuid.UUID
	// LiensDelta and DustDelta are the changes to the player's balances.
	// They are 0 when the event carries no money, and always 0 for escrow
	// and admin.* kinds: escrow moves liens the player still owns, and admin
	// money is only in liens.change / dust.change rows with Source admin.
	LiensDelta int64
	DustDelta  int64
	// RefID is the id of the trade, listing, dungeon run or whatever the
	// event came from; empty means none and is stored as NULL.
	RefID string
	// Data holds the details of the kind; see the shapes in kinds.go.
	Data map[string]any
}

// Opt adjusts an Event at its call site.
type Opt func(*Event)

// WithOther names the counterparty of a trade, a sale, an auction or an
// admin give.
func WithOther(playerID string) Opt {
	return func(e *Event) { e.OtherPlayerID = playerID }
}

// WithCard names the card an event is about.
func WithCard(id uuid.UUID) Opt {
	return func(e *Event) { e.CardID = &id }
}

// WithRef names the trade, listing, dungeon run or whatever an event came
// from.
func WithRef(id string) Opt {
	return func(e *Event) { e.RefID = id }
}

// WithData adds one detail to the event's Data map.
func WithData(key string, v any) Opt {
	return func(e *Event) {
		if e.Data == nil {
			e.Data = make(map[string]any, 1)
		}
		e.Data[key] = v
	}
}

// Record inserts the events in one batch, stamped with At = now in UTC. An
// empty OtherPlayerID or RefID is stored as NULL, and Data is always
// written — empty ({}) when there is nothing to say — so readers never
// special-case a NULL column.
func Record(ctx context.Context, tx *models.DB, evs ...Event) error {
	if len(evs) == 0 {
		return nil
	}

	rows := make([]*models.Event, 0, len(evs))
	for i := range evs {
		ev := &evs[i]
		rows = append(rows, &models.Event{
			At:            time.Now().UTC(),
			Kind:          string(ev.Kind),
			Source:        string(ev.Source),
			PlayerID:      ev.PlayerID,
			OtherPlayerID: nullIfEmpty(ev.OtherPlayerID),
			CardID:        ev.CardID,
			LiensDelta:    ev.LiensDelta,
			DustDelta:     ev.DustDelta,
			RefID:         nullIfEmpty(ev.RefID),
			Data:          nonNil(ev.Data),
		})
	}

	return tx.Events.Insert(ctx, rows...)
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonNil(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}
