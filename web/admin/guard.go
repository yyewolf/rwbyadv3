// Package admin serves the administration panel's API: what an admin can do
// to a player. The read only half lives in web/admin/monitoring, behind the
// same guard.
package admin

import (
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// Guard puts an operation behind the Discord login and the bot admin check:
// a request without a session is sent to log in, and one from anybody else
// is refused, whatever the pages say.
func Guard(humaAPI huma.API, cfg *env.Config, tag string) func(o *huma.Operation) {
	return func(o *huma.Operation) {
		o.Tags = []string{tag}
		o.Middlewares = huma.Middlewares{
			auth.DiscordHandler.RequireAuth(humaAPI, discord.WithRedirect(discord.RedirectAdmin)),
			requireAdmin(humaAPI, cfg),
			requireSameOrigin(humaAPI),
		}
		o.Security = discord.SessionSecurity
	}
}

func forbid(humaAPI huma.API, ctx huma.Context, message string) {
	err := api.NewStatusError(http.StatusForbidden, api.ErrorForbidden, message)
	ctx.SetHeader("Content-Type", "application/json")
	ctx.SetStatus(err.GetStatus())
	if err := humaAPI.Marshal(ctx.BodyWriter(), "application/json", err); err != nil {
		slog.Error("admin: could not write the forbidden response", "err", err)
	}
}

// requireAdmin runs behind RequireAuth, which put the session in the context,
// and refuses everyone who is not a bot admin.
func requireAdmin(humaAPI huma.API, cfg *env.Config) func(ctx huma.Context, next func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		session := websession.GetSessionFromContext(ctx.Context())
		if session == nil || !cfg.IsAdmin(session.PlayerID) {
			forbid(humaAPI, ctx, "You are not allowed to use the administration panel.")
			return
		}
		next(ctx)
	}
}

// requireSameOrigin refuses a write another site's page sent. The session
// cookie is SameSite=Lax, which still lets sibling subdomains send it;
// browsers name where a request comes from in Sec-Fetch-Site, which pages
// cannot forge.
func requireSameOrigin(humaAPI huma.API) func(ctx huma.Context, next func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		site := ctx.Header("Sec-Fetch-Site")
		if ctx.Method() != http.MethodGet && site != "" && site != "same-origin" {
			forbid(humaAPI, ctx, "This request came from another site.")
			return
		}
		next(ctx)
	}
}
