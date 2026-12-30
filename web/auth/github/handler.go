package github

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stars"
	"github.com/yyewolf/rwbyadv3/web/landing"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

type GithubAuthHandler struct {
	deps *deps.Deps
	cfg  *env.Config
	c    *oauth2.Config
}

// NewGithubAuthHandler serves the GitHub OAuth flow under prefix.
func NewGithubAuthHandler(deps *deps.Deps, mux *http.ServeMux, prefix string) {
	cfg := deps.Config

	redirectUri, err := url.JoinPath(cfg.Github.App.BaseURI, "/callback")
	if err != nil {
		slog.Error("error when building redirect uri", "err", err)
		os.Exit(1)
	}

	h := &GithubAuthHandler{
		deps: deps,
		cfg:  cfg,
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

	state, err := h.deps.DB.AuthStates.Find(r.Context(), stateId)
	if err != nil || !usable(state) {
		slog.Debug("state not found in DB or expired", "state", s)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	// The cookie ties the callback to the browser that started the flow.
	// It lives as long as a /star link and is sent on GitHub's top level
	// redirect back (Lax), never to scripts. It keeps the default path, as
	// before, so it replaces the cookie older visits left.
	improved := ImproveState(s)
	http.SetCookie(rw, &http.Cookie{
		Name:     "oauthstate",
		Value:    improved,
		MaxAge:   int(stars.LinkLifetime.Seconds()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	u := h.c.AuthCodeURL(improved)

	http.Redirect(rw, r, u, http.StatusTemporaryRedirect)
}

// usable says a state can still start or finish the star check: a star
// check for a player that has not expired.
func usable(state *models.AuthState) bool {
	return state.Type == models.GithubCheckStar && state.PlayerID != nil && time.Now().Before(state.ExpiresAt)
}

func (h *GithubAuthHandler) Callback(rw http.ResponseWriter, r *http.Request) {
	// Read oauthState from Cookie
	oauthState, err := r.Cookie("oauthstate")
	if err != nil || r.FormValue("state") != oauthState.Value {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	stateId, err := uuid.Parse(ReverseState(oauthState.Value))
	if err != nil {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	state, err := h.deps.DB.AuthStates.Find(r.Context(), stateId)
	if err != nil {
		slog.Debug("state not found in DB", "state", stateId)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	// A state is used once: only the request that deletes it goes on.
	if err := h.deps.DB.AuthStates.DeleteByID(r.Context(), state.ID); err != nil {
		slog.Debug("state already used", "state", state.ID)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}
	if !usable(state) {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	token, err := h.c.Exchange(r.Context(), r.FormValue("code"))
	if err != nil {
		slog.Debug("error invalid code", "err", err)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	h.CallbackCheckStars(rw, r, state, token)
}

// CallbackCheckStars asks GitHub who the token belongs to and whether they
// starred the repository, then pays the star reward. The token is only used
// for these two reads and never stored.
func (h *GithubAuthHandler) CallbackCheckStars(rw http.ResponseWriter, r *http.Request, state *models.AuthState, token *oauth2.Token) {
	ctx := r.Context()
	playerID := *state.PlayerID

	githubUser, err := h.deps.Github.GetTokenUser(ctx, token.AccessToken)
	if err != nil {
		slog.Error("error getting user", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	starred, err := h.deps.Github.CheckTokenUserStar(ctx, token.AccessToken, h.cfg.Github.Username, h.cfg.Github.Repository)
	if err != nil {
		slog.Error("error checking star", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	if !starred {
		h.dm(playerID, "You have not starred the repository yet. Star it, then use /star again.")
		slog.Debug("user has not starred", "state", state.ID)
		ErrorPage(rw, r, 0) // This will use the GitHub star error type
		return
	}

	if err := stars.CheckAccount(githubUser.GetCreatedAt().Time, time.Now()); err != nil {
		h.dm(playerID, fmt.Sprintf("Your GitHub account is too new to claim the star reward: accounts must be at least %d days old.", int(stars.MinAccountAge.Hours()/24)))
		landing.ErrorPage(rw, r, landing.ErrorGithubAccount)
		return
	}

	err = stars.Claim(ctx, h.deps.DB, playerID, fmt.Sprintf("%d", githubUser.GetID()), time.Now())
	switch {
	case errors.Is(err, stars.ErrAccountUsed):
		h.dm(playerID, "This GitHub account already claimed the star reward for another player.")
		landing.ErrorPage(rw, r, landing.ErrorGithubAccount)
		return
	case errors.Is(err, stars.ErrAlreadyClaimed):
		h.dm(playerID, "You already got your Rare box for starring the repository. Thank you!")
	case err != nil:
		slog.Error("can't claim the star reward", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	default:
		h.dm(playerID, stars.PaidMessage(h.deps.CommandMention("open")))
	}

	http.Redirect(rw, r, "/landing/discord/", http.StatusTemporaryRedirect)
}

// dm tells the player the outcome in their DMs. It is best effort: closed
// DMs must not undo a reward that is already paid.
func (h *GithubAuthHandler) dm(playerID, content string) {
	id, err := snowflake.Parse(playerID)
	if err != nil || h.deps.Client == nil {
		return
	}
	channel, err := h.deps.Client.Rest.CreateDMChannel(id)
	if err != nil {
		slog.Warn("can't create DM channel", "player", playerID, "err", err)
		return
	}
	if _, err := h.deps.Client.Rest.CreateMessage(channel.ID(), discord.NewMessageCreate().WithContent(content)); err != nil {
		slog.Warn("can't DM the star outcome", "player", playerID, "err", err)
	}
}
