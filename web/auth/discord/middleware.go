package discord

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/skudra-go/ant"

	"github.com/labstack/echo/v5"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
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

func doRedirect(c *echo.Context, options Options) string {
	uri, _ := url.Parse("/auth/discord/")

	values := uri.Query()
	values.Add("w", options.Redirect)
	for _, param := range options.RedirectParams {
		values.Add(param, c.Param(param))
	}
	uri.RawQuery = values.Encode()

	fmt.Println("Redirecting to:", uri.String())

	return uri.String()
}

func (h *DiscordAuthHandler) RequireAuth(opts ...OptionsFunc) func(next echo.HandlerFunc) echo.HandlerFunc {
	var options Options

	for _, opt := range opts {
		opt(&options)
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			// Get the cookie from the request
			currentCookie, err := c.Cookie("session")
			if err != nil {
				if options.DoRedirect {
					return api.SendRedirect(c, doRedirect(c, options))
				}

				logrus.WithError(err).Error("error getting session cookie")
				return ErrorPage(c, http.StatusUnauthorized)
			}

			// Get the session id
			sessionID := currentCookie.Value

			// Get the session
			session, err := h.app.Db().Cookies.
				Where(
					ant.Gt(&models.Cookies.ExpiresAt, time.Now()),
					ant.Eq(&models.Cookies.ID, sessionID),
				).
				IncludeOne(&models.Cookies.Player).
				Single(c.Request().Context())
			if err != nil {
				logrus.WithError(err).Error("error finding session")

				if options.DoRedirect {
					return api.SendRedirect(c, doRedirect(c, options))
				}

				return ErrorPage(c, http.StatusUnauthorized)
			}

			c.Set("session", session)

			return next(c)
		}
	}
}
