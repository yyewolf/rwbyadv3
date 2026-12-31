package discord

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

type Options struct {
	DoRedirect     bool
	Redirect       string
	RedirectParams []string
}

type OptionsFunc func(opts *Options)

func WithRedirect(to string, params ...string) OptionsFunc {
	return func(opts *Options) {
		opts.DoRedirect = true
		opts.Redirect = to
		opts.RedirectParams = params
	}
}

func doRedirect(ctx huma.Context, options Options) string {
	uri, _ := url.Parse("/auth/discord/")

	values := uri.Query()
	values.Add("w", options.Redirect)
	for _, param := range options.RedirectParams {
		values.Add(param, ctx.Param(param))
	}
	uri.RawQuery = values.Encode()

	slog.Debug("redirecting to login", "to", uri.String())

	return uri.String()
}

// RequireAuth is a middleware for operations of humaAPI that only logged in
// players may use: it puts their session in the request context, for
// websession.GetSessionFromContext.
func (h *DiscordAuthHandler) RequireAuth(humaAPI huma.API, opts ...OptionsFunc) func(ctx huma.Context, next func(huma.Context)) {
	var options Options

	for _, opt := range opts {
		opt(&options)
	}

	unauthorized := func(ctx huma.Context) {
		if !options.DoRedirect {
			ctx.SetHeader("Location", "/landing/error/?error="+errorType(http.StatusUnauthorized))
			ctx.SetStatus(http.StatusFound)
			return
		}

		err := api.Redirect(doRedirect(ctx, options))
		ctx.SetHeader("Content-Type", "application/json")
		ctx.SetStatus(err.GetStatus())
		if err := humaAPI.Marshal(ctx.BodyWriter(), "application/json", err); err != nil {
			slog.Error("error writing unauthorized response", "err", err)
		}
	}

	return func(ctx huma.Context, next func(huma.Context)) {
		// The Activity's iframe holds no cookies: its session arrives as an
		// Authorization bearer token, which comes before the web cookie.
		sessionID := ""
		if token, ok := strings.CutPrefix(ctx.Header("Authorization"), "Bearer "); ok {
			sessionID = strings.TrimSpace(token)
		}

		if sessionID == "" {
			// Get the cookie from the request
			currentCookie, err := huma.ReadCookie(ctx, "session")
			if err != nil {
				if !options.DoRedirect {
					slog.Error("error getting session cookie", "err", err)
				}
				unauthorized(ctx)
				return
			}
			sessionID = currentCookie.Value
		}

		// Get the session
		session, err := h.deps.DB.Cookies.
			Where(
				ant.Gt(&models.Cookies.ExpiresAt, time.Now()),
				ant.Eq(&models.Cookies.ID, sessionID),
			).
			IncludeOne(&models.Cookies.Player).
			Single(ctx.Context())
		if err != nil {
			slog.Error("error finding session", "err", err)
			unauthorized(ctx)
			return
		}

		if session.Player != nil && session.Player.Suspended(time.Now()) {
			refusal := api.NewStatusError(http.StatusForbidden, api.ErrorForbidden,
				session.Player.SuspendedFor(func(t time.Time) string { return t.UTC().Format("2 January 2006, 15:04 UTC") }))
			ctx.SetHeader("Content-Type", "application/json")
			ctx.SetStatus(refusal.GetStatus())
			if err := humaAPI.Marshal(ctx.BodyWriter(), "application/json", refusal); err != nil {
				slog.Error("error writing suspended response", "err", err)
			}
			return
		}

		next(huma.WithContext(ctx, websession.WithSession(ctx.Context(), session)))
	}
}

// SessionSecurity marks operations that RequireAuth guards in the OpenAPI
// document.
var SessionSecurity = []map[string][]string{{SessionSecurityScheme: {}}}

// SessionSecurityScheme is the name of the session cookie security scheme.
const SessionSecurityScheme = "session"
