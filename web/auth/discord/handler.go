package discord

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
	"golang.org/x/oauth2"
)

type DiscordAuthHandler struct {
	deps *deps.Deps
	cfg  *env.Config
	c    *oauth2.Config
}

// NewDiscordAuthHandler serves the Discord OAuth flow under prefix.
func NewDiscordAuthHandler(deps *deps.Deps, mux *http.ServeMux, prefix string) *DiscordAuthHandler {
	cfg := deps.Config

	redirectUri, err := url.JoinPath(cfg.Discord.App.BaseURI, "/callback")
	if err != nil {
		slog.Error("error when building redirect uri", "err", err)
		os.Exit(1)
	}

	h := &DiscordAuthHandler{
		deps: deps,
		cfg:  cfg,
		c: &oauth2.Config{
			RedirectURL:  redirectUri,
			ClientID:     cfg.Discord.App.ClientID,
			ClientSecret: cfg.Discord.App.ClientSecret,
			Scopes:       []string{"identify"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://discord.com/oauth2/authorize",
				TokenURL: "https://discord.com/api/oauth2/token",
			},
		},
	}

	mux.HandleFunc("GET "+prefix+"/{$}", h.BeginAuth)
	mux.HandleFunc("GET "+prefix+"/callback", h.Callback)

	return h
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

func (h *DiscordAuthHandler) BeginAuth(rw http.ResponseWriter, r *http.Request) {
	// Get state from query
	params := r.URL.Query()

	s := params.Get("s")
	w := params.Get("w")

	// w corresponds to the component calling, this tells us to create a state and redirect to the component
	if s == "" {
		redirectUri := "/"
		switch w {
		case RedirectMain:
			redirectUri = "/redirect/?to=main"
		case RedirectMarket:
			redirectUri = "/redirect/?to=market"
		case RedirectDungeons:
			redirectUri = "/redirect/?to=dungeons&dungeonId=" + url.QueryEscape(params.Get("dungeonId"))
		case RedirectTrades:
			redirectUri = "/redirect/?to=trades&playerId=" + params.Get("playerId")
		case RedirectBoxes:
			redirectUri = "/redirect/?to=boxes"
		case RedirectAdmin:
			redirectUri = "/admin/monitoring/"
		default:
			ErrorPage(rw, r, http.StatusForbidden)
			return
		}

		state := &models.AuthState{
			ExpiresAt:   time.Now().Add(24 * time.Hour),
			Type:        models.DiscordLogin,
			RedirectURI: redirectUri,
		}

		err := h.deps.DB.AuthStates.Insert(r.Context(), state)
		if err != nil {
			slog.Error("error inserting state", "err", err)
			ErrorPage(rw, r, http.StatusInternalServerError)
			return
		}

		s = state.ID.String()
	} else {
		stateId, err := uuid.Parse(s)
		if err != nil {
			slog.Debug("error parsing state", "err", err)
			ErrorPage(rw, r, http.StatusForbidden)
			return
		}

		_, err = h.deps.DB.AuthStates.Find(r.Context(), stateId)
		if err != nil {
			slog.Debug("state not found in DB", "state", s)
			ErrorPage(rw, r, http.StatusForbidden)
			return
		}
	}

	// Check if user is already logged in
	sessionID, err := r.Cookie("session")
	if err == nil {
		session, err := h.deps.DB.Cookies.Find(r.Context(), sessionID.Value)
		if err == nil && session.ExpiresAt.After(time.Now()) {
			redirectUri, err := websession.GetRedirectForW(w)
			if err != nil {
				redirectUri = "/"
			}
			http.Redirect(rw, r, redirectUri, http.StatusTemporaryRedirect)
			return
		}
	}

	state := ImproveState(s)
	http.SetCookie(rw, &http.Cookie{
		Name:     "oauthstate",
		Value:    state,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	u := h.c.AuthCodeURL(state)

	http.Redirect(rw, r, u, http.StatusTemporaryRedirect)
}

func (h *DiscordAuthHandler) Callback(rw http.ResponseWriter, r *http.Request) {
	// Read oauthState from Cookie
	oauthState, err := r.Cookie("oauthstate")
	if err != nil || r.FormValue("state") != oauthState.Value {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	s := ReverseState(oauthState.Value)

	stateId, err := uuid.Parse(s)
	if err != nil {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	state, err := h.deps.DB.AuthStates.Find(r.Context(), stateId)
	if err != nil {
		slog.Debug("state not found in DB", "state", s)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	// A state is used once, and not past its expiry: the daily cleanup
	// leaves expired states in the table for up to a day.
	if err := h.deps.DB.AuthStates.DeleteByID(r.Context(), state.ID); err != nil || !time.Now().Before(state.ExpiresAt) {
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	token, err := h.c.Exchange(context.Background(), r.FormValue("code"))
	if err != nil {
		slog.Debug("error invalid code", "err", err)
		ErrorPage(rw, r, http.StatusForbidden)
		return
	}

	switch state.Type {
	case models.DiscordLogin:
		h.CallbackLogin(rw, r, state, token)
		return
	}
	http.Redirect(rw, r, "/", http.StatusTemporaryRedirect)
}

func (h *DiscordAuthHandler) CallbackLogin(rw http.ResponseWriter, r *http.Request, state *models.AuthState, token *oauth2.Token) {
	// Get the user
	user, err := h.deps.Client.Rest.GetCurrentUser(token.AccessToken)
	if err != nil {
		slog.Error("error getting user", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	sessionID, err := websession.CreateSession(r.Context(), h.deps.DB, user.ID.String())
	if err != nil {
		slog.Error("error inserting session", "state", state.ID, "err", err)
		ErrorPage(rw, r, http.StatusInternalServerError)
		return
	}

	cookie := &http.Cookie{
		Name:     "session",
		Value:    sessionID,
		MaxAge:   7 * 24 * 60 * 60,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode, // Lax is important to allow auto auth when coming from discord
	}

	// Set the cookie
	http.SetCookie(rw, cookie)

	// return SuccessPageRedirect(c, "Successfully logged in, you should be redirected in a few seconds...", state.RedirectURI)
	http.Redirect(rw, r, state.RedirectURI, http.StatusTemporaryRedirect)
}
