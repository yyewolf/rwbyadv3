// Package monitoring serves the admin monitoring API, the JSON surface the
// /admin/monitoring pages read: one read-only look at the events ledger,
// the daily rollups and the live tables, behind a Discord session and a bot
// admin check. Nothing here writes.
package monitoring

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// Handler serves the admin monitoring API.
type Handler struct {
	deps *deps.Deps
}

// NewHandler registers the admin monitoring API on the huma API. Every
// operation sits behind the Discord session login — a request without one is
// sent to /auth/discord/ to log in — and behind an admin check in a Go
// middleware, so a non-admin never reads a byte whatever the pages say.
func NewHandler(deps *deps.Deps, humaAPI huma.API) {
	h := &Handler{deps: deps}

	g := huma.NewGroup(humaAPI, "/apis/admin/monitoring")
	admin := func(o *huma.Operation) {
		o.Tags = []string{"Admin monitoring"}
		o.Middlewares = huma.Middlewares{
			auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectAdmin)),
			requireAdmin(humaAPI, deps.Config),
		}
		o.Security = discord.SessionSecurity
	}

	huma.Get(g, "/me", h.me, admin)
	huma.Get(g, "/overview", h.overview, admin)
	huma.Get(g, "/economy", h.economy, admin)
	huma.Get(g, "/events", h.events, admin)
	huma.Get(g, "/alts", h.alts, admin)
	huma.Get(g, "/players", h.players, admin)
	huma.Get(g, "/players/{playerId}", h.player, admin)
	huma.Get(g, "/activity", h.activity, admin)
	huma.Get(g, "/onboarding", h.onboarding, admin)
	huma.Get(g, "/cards", h.cards, admin)
	huma.Get(g, "/market", h.market, admin)
	huma.Get(g, "/health", h.health, admin)
}

// requireAdmin is the middleware behind RequireAuth: it 403s everyone who
// is not a bot admin. The session is in the context when this runs; a
// missing one is refused the same way, never a panic.
func requireAdmin(humaAPI huma.API, cfg *env.Config) func(ctx huma.Context, next func(huma.Context)) {
	forbidden := func(ctx huma.Context) {
		err := api.NewStatusError(http.StatusForbidden, api.ErrorForbidden, "You are not allowed to read the monitoring dashboard.")
		ctx.SetHeader("Content-Type", "application/json")
		ctx.SetStatus(err.GetStatus())
		if err := humaAPI.Marshal(ctx.BodyWriter(), "application/json", err); err != nil {
			slog.Error("monitoring: could not write the forbidden response", "err", err)
		}
	}

	return func(ctx huma.Context, next func(huma.Context)) {
		session := websession.GetSessionFromContext(ctx.Context())
		if session == nil || !cfg.IsAdmin(session.PlayerID) {
			forbidden(ctx)
			return
		}
		next(ctx)
	}
}

// adminMeOutput tells the page whether the session's player may read the
// dashboard, so it can show "not allowed" without probing the others.
type adminMeOutput struct {
	IsAdmin bool `json:"isAdmin"`
}

func (h *Handler) me(ctx context.Context, _ *struct{}) (*api.Output[adminMeOutput], error) {
	session := websession.GetSessionFromContext(ctx)
	return api.OK(adminMeOutput{IsAdmin: h.deps.Config.IsAdmin(session.PlayerID)}), nil
}

// defaultLimit is the page size a list without a limit asks for, and
// maxLimit the biggest one it may ask for.
const (
	defaultLimit = 50
	maxLimit     = 200
)

// clampLimit pulls the asked page size into [1, maxLimit]; a missing or
// non-positive one means the default.
func clampLimit(limit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	return min(limit, maxLimit)
}

// cursorSep separates the two halves of a list cursor.
const cursorSep = "|"

// encodeCursor joins a row's position into the "at|id" cursor the lists
// hand back for the next page: an RFC3339Nano moment and the row id, in
// UTC so the cursor never carries an offset the query string would mangle.
func encodeCursor(at time.Time, id string) string {
	return at.UTC().Format(time.RFC3339Nano) + cursorSep + id
}

// likePattern wraps s into a LIKE/ILIKE pattern with the wildcard
// characters — %, _ — and the escape character itself escaped, so a search
// for foo_bar matches foo_bar and never fooXbar. Postgres' LIKE escapes
// with the backslash by default.
func likePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// decodeCursor splits and parses an at|id cursor. Garbage is an error, so
// the caller answers 400 rather than paging wrong.
func decodeCursor(s string) (time.Time, string, error) {
	when, id, ok := strings.Cut(s, cursorSep)
	if !ok || when == "" || id == "" {
		return time.Time{}, "", fmt.Errorf("cursor is not %s<time>%s<id>", cursorSep, cursorSep)
	}
	t, err := time.Parse(time.RFC3339Nano, when)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("cursor time %q: %w", when, err)
	}
	return t, id, nil
}

// parseRange maps the range parameter onto how far back the series reach:
// the given days including today, or every stored day for all. Empty asks
// for the default. An unknown value is an error, so the caller answers 400
// instead of reading a silently different window.
func parseRange(r string) (start time.Time, all bool, err error) {
	var days int
	switch r {
	case "", "30d":
		days = 30
	case "7d":
		days = 7
	case "90d":
		days = 90
	case "all":
		return time.Time{}, true, nil
	default:
		return time.Time{}, false, fmt.Errorf("range must be 7d, 30d, 90d or all")
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	return today.AddDate(0, 0, -(days - 1)), false, nil
}

// parseWhen reads a from/to bound: an RFC3339 moment, or a YYYY-MM-DD day
// that covers the whole day — a from starts at its midnight, a to ends
// after it. Anything else is an error.
func parseWhen(s string, end bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("from and to take YYYY-MM-DD or RFC3339")
	}
	if end {
		return day.AddDate(0, 0, 1), nil
	}
	return day, nil
}

// statKey keys one daily_stats value: its metric and its dimension.
type statKey struct {
	metric    string
	dimension string
}

// dayStats is one day's metric values, keyed metric/dimension.
type dayStats map[statKey]float64

// statsRow scans one daily_stats row.
type statsRow struct {
	Day       time.Time
	Metric    string
	Dimension string
	Value     float64
}

// loadDayStats reads the daily_stats rows from start (a date, or the zero
// time for everything) and stamps today's live computation on top, so the
// series are never a day behind. It returns each day's values keyed by its
// YYYY-MM-DD day, and the days themselves, oldest first.
func loadDayStats(ctx context.Context, db *models.DB, start time.Time) (map[string]dayStats, []time.Time, error) {
	rows, err := ant.Raw[statsRow](db,
		`SELECT day, metric, dimension, value FROM daily_stats WHERE day >= $1::date ORDER BY day`,
		start,
	).All(ctx)
	if err != nil {
		return nil, nil, err
	}

	days := map[string]dayStats{}
	add := func(day time.Time, metric, dimension string, value float64) {
		key := day.Format(time.DateOnly)
		if days[key] == nil {
			days[key] = dayStats{}
		}
		days[key][statKey{metric, dimension}] = value
	}
	for _, r := range rows {
		add(r.Day.UTC().Truncate(24*time.Hour), r.Metric, r.Dimension, r.Value)
	}

	today, err := monitor.Today(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range today {
		add(r.Day.UTC().Truncate(24*time.Hour), r.Metric, r.Dimension, r.Value)
	}

	ordered := make([]time.Time, 0, len(days))
	for key := range days {
		day, err := time.Parse(time.DateOnly, key)
		if err != nil {
			continue
		}
		ordered = append(ordered, day)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Before(ordered[j]) })
	return days, ordered, nil
}

// currencyPoint is a day's pair of currency numbers, the shape the supply
// series share.
type currencyPoint struct {
	Day   string  `json:"day"`
	Liens float64 `json:"liens"`
	Dust  float64 `json:"dust"`
}

// countPoint is a day's single number.
type countPoint struct {
	Day   string  `json:"day"`
	Count float64 `json:"count"`
}

// eventItem is one recorded event, the shape every event list shares. The
// absent ids and refs come through as "" and the data as the jsonb it is.
type eventItem struct {
	ID            string         `json:"id"`
	At            time.Time      `json:"at"`
	Kind          string         `json:"kind"`
	Source        string         `json:"source"`
	PlayerID      string         `json:"playerId"`
	OtherPlayerID string         `json:"otherPlayerId"`
	CardID        string         `json:"cardId"`
	LiensDelta    int64          `json:"liensDelta"`
	DustDelta     int64          `json:"dustDelta"`
	RefID         string         `json:"refId"`
	Data          map[string]any `json:"data"`
}

// eventItems maps event rows onto their wire shape.
func eventItems(rows []*models.Event) []eventItem {
	items := make([]eventItem, 0, len(rows))
	for _, r := range rows {
		item := eventItem{
			ID:         r.ID.String(),
			At:         r.At,
			Kind:       r.Kind,
			Source:     r.Source,
			PlayerID:   r.PlayerID,
			LiensDelta: r.LiensDelta,
			DustDelta:  r.DustDelta,
			Data:       r.Data,
		}
		if item.Data == nil {
			item.Data = map[string]any{}
		}
		if r.OtherPlayerID != nil {
			item.OtherPlayerID = *r.OtherPlayerID
		}
		if r.CardID != nil {
			item.CardID = r.CardID.String()
		}
		if r.RefID != nil {
			item.RefID = *r.RefID
		}
		items = append(items, item)
	}
	return items
}

// pageBefore is the keyset predicate of a newest-first page that continues
// after (at, id): the rows that sort after it, i.e. strictly older ones, or
// same-instant ones with a smaller id. atField and idField name the two
// columns; the probe types carry them.
func pageBefore[TAt, TID comparable](atField *TAt, idField *TID, at TAt, id TID) ant.Cond {
	return ant.Or(
		ant.Lt(atField, at),
		ant.And(ant.Eq(atField, at), ant.Lt(idField, id)),
	)
}

// playersCount is how many players the game has; an error reads as 0 and is
// logged, never failed over: the headline is a garnish, the series are the
// meal.
func playersCount(ctx context.Context, h *Handler) int64 {
	n, err := h.deps.DB.Players.Count(ctx)
	if err != nil {
		slog.Error("monitoring: could not count the players", "err", err)
		return 0
	}
	return n
}
