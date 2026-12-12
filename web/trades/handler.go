package trades

import (
	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	"log/slog"
)

type TradeApiHandler struct {
	app interfaces.App
}

// HandleErrorJson logs err and is an internal error showing userMessage.
func HandleErrorJson(err error, userMessage string) error {
	slog.Error(userMessage, "err", err)
	return api.InternalError(userMessage)
}

// NewTradesHandler serves the trades API under prefix.
func NewTradesHandler(app interfaces.App, humaAPI huma.API, prefix string) {
	handler := TradeApiHandler{app: app}
	g := huma.NewGroup(humaAPI, prefix)

	requireAuth := func(params ...string) func(o *huma.Operation) {
		return func(o *huma.Operation) {
			o.Tags = []string{"Trades"}
			o.Middlewares = huma.Middlewares{auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectTrades, params...))}
			o.Security = discord.SessionSecurity
		}
	}

	huma.Get(g, "/self/cards", handler.MyCards, requireAuth())
	huma.Post(g, "/{playerId}", handler.CreateTrade, requireAuth("playerId"))
	huma.Get(g, "/{playerId}/cards", handler.TheirCards, requireAuth("playerId"))
}

// PlayerInput names a player by their Discord ID.
type PlayerInput struct {
	PlayerID string `path:"playerId" doc:"Discord ID of the player"`
}
