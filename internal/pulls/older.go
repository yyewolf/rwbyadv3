package pulls

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	// OlderPage is how many pulls one page of Older holds.
	OlderPage = 24
	// maxOlderReads is how many Older reads may run at once; the next ones
	// wait. The route is public, so it must not take every connection.
	maxOlderReads = 4
	// releasedAfter is when a pull is surely released: the longest delay,
	// and some margin for the time between its event and its Publish.
	releasedAfter = 30 * time.Second
)

// ErrUnknownKey reports a key that belongs to no pull.
var ErrUnknownKey = errors.New("pulls: unknown key")

// Page is one page of older pulls, newest first. Pulls is never null in
// JSON; More tells whether another page follows.
type Page struct {
	Pulls []Pull `json:"pulls"`
	More  bool   `json:"more"`
}

// Older reads the page of pulls that follows the one with the given key,
// straight from the ledger. Pulls that may still wait for their release are
// left out: the stream brings those.
func (f *Feed) Older(ctx context.Context, before string) (Page, error) {
	id, ok := f.keys.cardID(before)
	if !ok {
		return Page{}, ErrUnknownKey
	}
	if f.db == nil {
		return Page{}, errors.New("pulls: no database to read from")
	}

	select {
	case f.olderSlots <- struct{}{}:
		defer func() { <-f.olderSlots }()
	case <-ctx.Done():
		return Page{}, ctx.Err()
	}

	type position struct {
		At time.Time
		ID uuid.UUID
	}
	from, err := ant.Raw[position](f.db, `
SELECT at, id FROM events
WHERE card_id = $1 AND kind = 'card.created'
LIMIT 1`, id).First(ctx)
	if models.IsNotFound(err) {
		return Page{}, ErrUnknownKey
	}
	if err != nil {
		return Page{}, err
	}

	// at <= $1 repeats what the row comparison says, for the index on
	// (kind, at). One row past the page tells whether more follow.
	rows, err := ant.Raw[eventRow](f.db, `
SELECT at, card_id,
       COALESCE(data->>'type', '') AS card_type,
       COALESCE(data->>'rarity', '') AS rarity,
       COALESCE(data->>'iv', '') AS iv
FROM events
WHERE kind = 'card.created' AND source <> 'admin' AND card_id IS NOT NULL
  AND at <= $1 AND (at, id) < ($1, $2) AND at <= $3
ORDER BY at DESC, id DESC
LIMIT $4`, from.At, from.ID, f.now().Add(-releasedAfter), OlderPage+1).All(ctx)
	if err != nil {
		return Page{}, err
	}

	page := Page{Pulls: make([]Pull, 0, OlderPage), More: len(rows) > OlderPage}
	for _, row := range rows[:min(len(rows), OlderPage)] {
		page.Pulls = append(page.Pulls, f.pullOfRow(row))
	}
	return page, nil
}
