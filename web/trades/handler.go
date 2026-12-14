package trades

import (
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
)

type TradeApiHandler struct {
	deps *deps.Deps
}

// HandleErrorJson logs err and is an internal error showing userMessage.
func HandleErrorJson(err error, userMessage string) error {
	slog.Error(userMessage, "err", err)
	return api.InternalError(userMessage)
}

// operationOption decorates an operation, here to make it require a logged in
// player. The params of a guard are the path parameters a login redirect keeps.
type operationOption = func(o *huma.Operation)

// NewTradesHandler serves the trades API under prefix.
func NewTradesHandler(deps *deps.Deps, humaAPI huma.API, prefix string) {
	g := huma.NewGroup(humaAPI, prefix)

	requireAuth := func(params ...string) operationOption {
		return func(o *huma.Operation) {
			o.Tags = []string{"Trades"}
			o.Middlewares = huma.Middlewares{auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectTrades, params...))}
			o.Security = discord.SessionSecurity
		}
	}

	(&TradeApiHandler{deps: deps}).register(g, requireAuth)
}

// register adds the routes to g. Tests pass their own guard.
func (h *TradeApiHandler) register(g huma.API, requireAuth func(params ...string) operationOption) {
	huma.Get(g, "/inbox", h.Inbox, requireAuth())
	huma.Get(g, "/intent", h.Intent, requireAuth())
	huma.Get(g, "/self/cards", h.MyCards, requireAuth())
	huma.Get(g, "/cards/{playerId}", h.TheirCards, requireAuth("playerId"))
	huma.Post(g, "/{playerId}", h.CreateTrade, requireAuth("playerId"))
	huma.Get(g, "/offer/{id}", h.GetOffer, requireAuth())
	huma.Post(g, "/offer/{id}/accept", h.Accept, requireAuth())
	huma.Post(g, "/offer/{id}/decline", h.Decline, requireAuth())
	huma.Post(g, "/offer/{id}/cancel", h.Cancel, requireAuth())
	huma.Post(g, "/offer/{id}/counter", h.Counter, requireAuth())
}

// PlayerInput names a player by their Discord ID.
type PlayerInput struct {
	PlayerID string `path:"playerId" doc:"Discord ID of the player"`
}

// OfferInput names an offer.
type OfferInput struct {
	ID string `path:"id" doc:"ID of the offer"`
}

// now is the clock the service uses, so views and rules agree on expiry.
func (h *TradeApiHandler) now() time.Time {
	if h.deps.Trades.Now != nil {
		return h.deps.Trades.Now()
	}
	return time.Now()
}
