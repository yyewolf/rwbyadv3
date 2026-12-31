package monitoring

import (
	"context"
	"log/slog"
	"strings"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// eventsInput is one page of the event ledger, with every filter the page
// offers. Empty filters match everything; a from or to that covers whole
// days takes YYYY-MM-DD, an exact moment RFC3339.
type eventsInput struct {
	Player string `query:"player" doc:"Only the events about this player"`
	Other  string `query:"other" doc:"Only the events naming this counterparty"`
	Kind   string `query:"kind" doc:"Only this event kind, or any of a comma separated list"`
	Source string `query:"source" doc:"Only this source"`
	Card   string `query:"card" doc:"Only the events about this card id"`
	Ref    string `query:"ref" doc:"Only the events of this trade, listing or run id"`
	From   string `query:"from" doc:"Not older than this day or moment"`
	To     string `query:"to" doc:"Not newer than this day or moment"`
	Cursor string `query:"cursor" doc:"The previous page's nextCursor"`
	Limit  int    `query:"limit" doc:"Page size, 1 to 200, 50 by default"`
}

// eventsPage is one page of the ledger, newest first, with the cursor the
// next page continues after — empty once the end is reached.
type eventsPage struct {
	Items      []eventItem `json:"items"`
	NextCursor string      `json:"nextCursor"`
}

// events answers one page of the events ledger. The page walks by the
// (at, id) keyset, so a row written between two pages never shifts the
// others under the reader's feet.
func (h *Handler) events(ctx context.Context, in *eventsInput) (*api.Output[eventsPage], error) {
	limit := clampLimit(in.Limit)

	conds := []ant.Cond{}
	if in.Player != "" {
		conds = append(conds, ant.Eq(&models.Events.PlayerID, in.Player))
	}
	if in.Other != "" {
		// The column is nullable: compare with plain SQL rather than a nil
		// pointer.
		conds = append(conds, ant.SQLCond("other_player_id = ?", in.Other))
	}
	if in.Kind != "" {
		conds = append(conds, ant.In(&models.Events.Kind, strings.Split(in.Kind, ",")...))
	}
	if in.Source != "" {
		conds = append(conds, ant.Eq(&models.Events.Source, in.Source))
	}
	if in.Card != "" {
		cardID, err := uuid.Parse(in.Card)
		if err != nil {
			return nil, api.BadRequest("card must be a card id.")
		}
		conds = append(conds, ant.SQLCond("card_id = ?", cardID))
	}
	if in.Ref != "" {
		// RefID is a nullable text column (the trade, listing or run the
		// event came from), so the exact match goes through plain SQL and
		// the value stays a bound parameter.
		conds = append(conds, ant.SQLCond("ref_id = ?", in.Ref))
	}
	if in.From != "" {
		from, err := parseWhen(in.From, false)
		if err != nil {
			return nil, api.BadRequest("from must be YYYY-MM-DD or RFC3339.")
		}
		conds = append(conds, ant.Gte(&models.Events.At, from))
	}
	if in.To != "" {
		to, err := parseWhen(in.To, true)
		if err != nil {
			return nil, api.BadRequest("to must be YYYY-MM-DD or RFC3339.")
		}
		conds = append(conds, ant.Lt(&models.Events.At, to))
	}
	if in.Cursor != "" {
		at, id, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, api.BadRequest("cursor is not valid.")
		}
		eventID, err := uuid.Parse(id)
		if err != nil {
			return nil, api.BadRequest("cursor is not valid.")
		}
		conds = append(conds, pageBefore(&models.Events.At, &models.Events.ID, at, eventID))
	}

	// One more than the page tells whether a next one exists.
	rows, err := h.deps.DB.Events.
		Where(conds...).
		OrderByDesc(&models.Events.At).
		ThenByDesc(&models.Events.ID).
		Limit(limit + 1).
		All(ctx)
	if err != nil {
		return nil, handleErr("could not read the events", err)
	}

	page := eventsPage{Items: eventItems(first(rows, limit))}
	if len(rows) > limit {
		last := rows[limit-1]
		page.NextCursor = encodeCursor(last.At, last.ID.String())
	}
	return api.OK(page), nil
}

// first returns at most n rows.
func first[T any](rows []T, n int) []T {
	if len(rows) > n {
		return rows[:n]
	}
	return rows
}

// handleErr logs a database failure and turns it into the envelope's
// internal error, so a bad day never leaks a driver message to the page.
func handleErr(what string, err error) error {
	slog.Error("monitoring: "+what, "err", err)
	return api.InternalError("An error occurred while reading the monitoring data.")
}
