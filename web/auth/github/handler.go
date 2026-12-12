package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/skudra-go/ant"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

type GithubAuthHandler struct {
	app interfaces.App
	cfg *env.Config
	c   *oauth2.Config

	*echo.Group
}

func NewGithubAuthHandler(app interfaces.App, g *echo.Group) {
	cfg := app.Config()

	redirectUri, err := url.JoinPath(cfg.Github.App.BaseURI, "/callback")
	if err != nil {
		slog.Error("error when building redirect uri", "err", err)
		os.Exit(1)
	}

	h := &GithubAuthHandler{
		app: app,
		cfg: cfg,
		c: &oauth2.Config{
			RedirectURL:  redirectUri,
			ClientID:     cfg.Github.App.ClientID,
			ClientSecret: cfg.Github.App.ClientSecret,
			Scopes:       []string{"read:user"},
			Endpoint:     github.Endpoint,
		},
		Group: g,
	}

	g.GET("/", h.BeginAuth())
	g.GET("/callback", h.Callback())
}

func ImproveState(s string) string {
	b := make([]byte, 16)
	rand.Read(b)
	state := base64.URLEncoding.EncodeToString(b)
	return s + "/" + state
}

func ReverseState(s string) string {
	return strings.Split(s, "/")[0]
}

func (h *GithubAuthHandler) BeginAuth() echo.HandlerFunc {
	return func(c *echo.Context) error {
		// Get state from query
		s := c.QueryParam("s")

		stateId, err := uuid.Parse(s)
		if err != nil {
			slog.Debug("error parsing state", "err", err)
			return ErrorPage(c, http.StatusForbidden)
		}

		_, err = h.app.Db().AuthStates.Find(c.Request().Context(), stateId)
		if err != nil {
			slog.Debug("state not found in DB", "state", s)
			return ErrorPage(c, http.StatusForbidden)
		}

		state := ImproveState(s)
		c.SetCookie(&http.Cookie{
			Name:    "oauthstate",
			Value:   state,
			Expires: time.Now().Add(365 * 24 * time.Hour),
		})
		u := h.c.AuthCodeURL(state)

		return c.Redirect(http.StatusTemporaryRedirect, u)
	}
}

func (h *GithubAuthHandler) Callback() echo.HandlerFunc {
	return func(c *echo.Context) error {
		// Read oauthState from Cookie
		oauthState, err := c.Cookie("oauthstate")
		if err != nil || c.FormValue("state") != oauthState.Value {
			return ErrorPage(c, http.StatusForbidden)
		}

		s := ReverseState(oauthState.Value)

		state, err := h.app.Db().AuthStates.Find(c.Request().Context(), uuid.MustParse(s))
		if err != nil {
			slog.Debug("state not found in DB", "state", s)
			return ErrorPage(c, http.StatusForbidden)
		}

		h.app.Db().AuthStates.DeleteByID(c.Request().Context(), state.ID)

		token, err := h.c.Exchange(context.Background(), c.FormValue("code"))
		if err != nil {
			slog.Debug("error invalid code", "err", err)
			return ErrorPage(c, http.StatusForbidden)
		}

		switch state.Type {
		case models.GithubCheckStar:
			return h.CallbackCheckStars(state, token)(c)
		}
		return c.Redirect(http.StatusTemporaryRedirect, "/")
	}
}

func (h *GithubAuthHandler) CallbackCheckStars(state *models.AuthState, token *oauth2.Token) echo.HandlerFunc {
	return func(c *echo.Context) error {
		// Get the user
		githubUser, err := h.app.Github().GetTokenUser(token.AccessToken)
		if err != nil {
			slog.Error("error getting user", "state", state.ID, "err", err)
			return ErrorPage(c, http.StatusInternalServerError)
		}

		starred, err := h.app.Github().CheckTokenUserStar(token.AccessToken, h.cfg.Github.Username, h.cfg.Github.Repository)
		if err != nil {
			slog.Error("error checking star", "state", state.ID, "err", err)
			return ErrorPage(c, http.StatusInternalServerError)
		}

		// Send a DM
		channel, err := h.app.Client().Rest.CreateDMChannel(snowflake.MustParse(*state.PlayerID))
		if err != nil {
			slog.Error("can't create DM channel", "state", state.ID, "err", err)
			return ErrorPage(c, http.StatusInternalServerError)
		}

		if !starred {
			h.app.Client().Rest.CreateMessage(channel.ID(),
				discord.NewMessageCreate().
					WithContentf("You have not starred the repository, you can try again by using the same command."),
			)

			slog.Debug("user has not starred", "state", state.ID)
			return ErrorPage(c, 0) // This will use the GitHub star error type
		}

		// ok, we save the user and has_starred
		_, err = h.app.Db().GithubStars.
			Where(ant.Eq(&models.GithubStars.PlayerID, *state.PlayerID)).
			Update(c.Request().Context(),
				ant.Set(&models.GithubStars.GithubUserID, fmt.Sprintf("%d", githubUser.GetID())),
				ant.Set(&models.GithubStars.HasStarred, true),
			)
		if err != nil {
			slog.Error("can't get github star", "state", state.ID, "err", err)
			return ErrorPage(c, http.StatusInternalServerError)
		}

		h.app.Client().Rest.CreateMessage(channel.ID(),
			discord.NewMessageCreate().
				WithContentf("Your star has been taken into account!"),
		)

		return c.Redirect(http.StatusTemporaryRedirect, "/landing/discord/")
	}
}
