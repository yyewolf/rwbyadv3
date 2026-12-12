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
}

// NewGithubAuthHandler serves the GitHub OAuth flow under prefix.
func NewGithubAuthHandler(app interfaces.App, mux *http.ServeMux, prefix string) {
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
	}

	mux.HandleFunc("GET "+prefix+"/{$}", h.BeginAuth)
	mux.HandleFunc("GET "+prefix+"/callback", h.Callback)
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

func (h *GithubAuthHandler) BeginAuth(rw http.ResponseWriter, r *http.Request) {
	// Get state from query
	s := r.URL.Query().Get("s")

	stateId, err := uuid.Parse(s)
	if err != nil {
		slog.Debug("error parsing state", "err", err)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	_, err = h.app.Db().AuthStates.Find(r.Context(), stateId)
	if err != nil {
		slog.Debug("state not found in DB", "state", s)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	state := ImproveState(s)
	http.SetCookie(rw, &http.Cookie{
		Name:    "oauthstate",
		Value:   state,
		Expires: time.Now().Add(365 * 24 * time.Hour),
	})
	u := h.c.AuthCodeURL(state)

	http.Redirect(rw, r, u, http.StatusTemporaryRedirect)
}

func (h *GithubAuthHandler) Callback(rw http.ResponseWriter, r *http.Request) {
	// Read oauthState from Cookie
	oauthState, err := r.Cookie("oauthstate")
	if err != nil || r.FormValue("state") != oauthState.Value {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	s := ReverseState(oauthState.Value)

	state, err := h.app.Db().AuthStates.Find(r.Context(), uuid.MustParse(s))
	if err != nil {
		slog.Debug("state not found in DB", "state", s)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	h.app.Db().AuthStates.DeleteByID(r.Context(), state.ID)

	token, err := h.c.Exchange(context.Background(), r.FormValue("code"))
	if err != nil {
		slog.Debug("error invalid code", "err", err)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	switch state.Type {
	case models.GithubCheckStar:
		h.CallbackCheckStars(rw, r, state, token)
		return
	}
	http.Redirect(rw, r, "/", http.StatusTemporaryRedirect)
}

func (h *GithubAuthHandler) CallbackCheckStars(rw http.ResponseWriter, r *http.Request, state *models.AuthState, token *oauth2.Token) {
	// Get the user
	githubUser, err := h.app.Github().GetTokenUser(token.AccessToken)
	if err != nil {
		slog.Error("error getting user", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	starred, err := h.app.Github().CheckTokenUserStar(token.AccessToken, h.cfg.Github.Username, h.cfg.Github.Repository)
	if err != nil {
		slog.Error("error checking star", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	// Send a DM
	channel, err := h.app.Client().Rest.CreateDMChannel(snowflake.MustParse(*state.PlayerID))
	if err != nil {
		slog.Error("can't create DM channel", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	if !starred {
		h.app.Client().Rest.CreateMessage(channel.ID(),
			discord.NewMessageCreate().
				WithContentf("You have not starred the repository, you can try again by using the same command."),
		)

		slog.Debug("user has not starred", "state", state.ID)
		ErrorPage(rw, r, 0) // This will use the GitHub star error type
		return
	}

	// ok, we save the user and has_starred
	_, err = h.app.Db().GithubStars.
		Where(ant.Eq(&models.GithubStars.PlayerID, *state.PlayerID)).
		Update(r.Context(),
			ant.Set(&models.GithubStars.GithubUserID, fmt.Sprintf("%d", githubUser.GetID())),
			ant.Set(&models.GithubStars.HasStarred, true),
		)
	if err != nil {
		slog.Error("can't get github star", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	h.app.Client().Rest.CreateMessage(channel.ID(),
		discord.NewMessageCreate().
			WithContentf("Your star has been taken into account!"),
	)

	http.Redirect(rw, r, "/landing/discord/", http.StatusTemporaryRedirect)
}
