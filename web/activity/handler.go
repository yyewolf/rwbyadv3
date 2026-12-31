package activity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/discordproxy"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/settings"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// Handler serves the Activity's API: what the page inside Discord calls to
// learn who is playing, and to get a session.
type Handler struct {
	deps  *deps.Deps
	oauth OAuth

	// settings serves the settings screen; instances asks Discord where an
	// Activity runs. Both are built from deps and swapped for fakes by the
	// tests.
	settings  *settings.Service
	instances *activities.Client

	// proxy guards every activity request with Discord's proxy signature
	// check.
	proxy func(http.Handler) http.Handler

	// upgrade runs the card EV minigame for the Forge endpoints: built once
	// here, with its auto-bank worker registered by the chat command, since
	// the bot process is the one that runs job workers.
	upgrade *upgrade.Engine

	// grimm runs the solo Grimm fights Home starts, nil without an engine.
	grimm *pve.Engine

	// upgradeRNG and upgradeNow replace the engine's rolls and clock in
	// tests, through options set from the test file.
	upgradeRNG func() lootkit.Source
	upgradeNow func() time.Time
}

// Option customizes the handler. Tests use it to swap the settings service
// or the instance client for fakes.
type Option func(*Handler)

// WithDiscord serves the settings screen's Discord lookups from the given
// implementation instead of the bot's REST client.
func WithDiscord(d settings.Discord) Option {
	return func(h *Handler) {
		h.settings = settings.NewService(h.deps.DB, d)
	}
}

// WithGrimm starts the solo Grimm fights on the process's engine.
func WithGrimm(e *pve.Engine) Option {
	return func(h *Handler) { h.grimm = e }
}

// WithInstances asks Discord about Activity instances through the given
// client.
func WithInstances(c *activities.Client) Option {
	return func(h *Handler) { h.instances = c }
}

// NewHandler registers the Activity API on the web mux: every endpoint is
// behind the Discord proxy check, and /me behind the session auth too.
func NewHandler(d *deps.Deps, api huma.API, mux *http.ServeMux, oauth OAuth, opts ...Option) {
	h := &Handler{
		deps:      d,
		oauth:     oauth,
		proxy:     discordproxy.RequireProxy(d.Config),
		instances: d.Instances,
	}
	h.settings = settings.NewService(d.DB, defaultDiscord(d))
	for _, opt := range opts {
		opt(h)
	}
	h.upgrade = upgrade.NewEngine(upgrade.Deps{DB: d.DB, Jobs: d.Jobs})
	if h.upgradeRNG != nil {
		h.upgrade.SetRNG(h.upgradeRNG)
	}
	if h.upgradeNow != nil {
		h.upgrade.SetNow(h.upgradeNow)
	}
	h.register(api, mux)
}

// defaultDiscord is the settings screen's Discord lookups: the bot's REST
// client, or refusals when the handler was built without a bot (tests that
// never reach the settings endpoints).
func defaultDiscord(d *deps.Deps) settings.Discord {
	if d.Client == nil {
		return missingDiscord{}
	}
	return settings.NewBotDiscord(d.Client.Rest)
}

// missingDiscord is the lookups of a handler built without a bot client.
type missingDiscord struct{}

func (missingDiscord) CanManage(context.Context, string, string) (bool, error) {
	return false, errors.New("activity: no Discord client")
}

func (missingDiscord) TextChannels(context.Context, string) ([]settings.Channel, error) {
	return nil, errors.New("activity: no Discord client")
}

// register adds every Activity route to the mux and the huma API.
func (h *Handler) register(api huma.API, mux *http.ServeMux) {
	// The Activity's own endpoints answer plain JSON, not the web API's
	// envelope: the page needs exact shapes and codes.
	mux.Handle("GET /apis/activity/config", h.proxy(http.HandlerFunc(h.config)))
	mux.Handle("POST /apis/activity/token", h.proxy(http.HandlerFunc(h.token)))
	mux.Handle("POST /apis/activity/begin", h.proxy(http.HandlerFunc(h.begin)))
	if h.deps.Config.Mode == env.Dev {
		// A dev shortcut to open the Activity in a plain browser, logged
		// in as any player, or starting one: it never exists outside dev
		// mode.
		mux.Handle("POST /apis/activity/dev-login", h.proxy(http.HandlerFunc(h.devLogin)))
		mux.Handle("POST /apis/activity/dev-begin", h.proxy(http.HandlerFunc(h.devBegin)))
	}

	g := huma.NewGroup(api, "/apis/activity")
	authed := h.authed(g)
	huma.Get(g, "/me", h.me, authed)
	huma.Get(g, "/launch", h.launch, authed)
	h.registerSettings(g, authed)
	h.registerCards(g, authed)
	h.registerShop(g, authed)
	h.registerMissions(g, authed)
	h.registerDungeon(g, authed)
	h.registerGrimm(g, authed)
	h.registerUpgrade(g, authed)
	h.registerFirstSteps(g, authed)
}

// authed is the middleware stack of the session-authenticated endpoints:
// the Discord proxy check, then the session, then the activity mark, which
// runs once the session is in the context.
func (h *Handler) authed(g huma.API) func(o *huma.Operation) {
	return func(o *huma.Operation) {
		o.Tags = []string{"Activity"}
		o.Middlewares = huma.Middlewares{h.proxyHuma(), auth.DiscordHandler.RequireAuth(g), h.seenHuma()}
		o.Security = discord.SessionSecurity
	}
}

// seenHuma marks the session's player active for the day on every
// authenticated Activity request: a player who only browses still counts.
func (h *Handler) seenHuma() func(ctx huma.Context, next func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if session := websession.GetSessionFromContext(ctx.Context()); session != nil {
			h.deps.Monitor.Seen(session.PlayerID)
		}
		next(ctx)
	}
}

// proxyHuma runs the http proxy check for a huma operation: the check either
// lets the request through untouched, or writes its refusal itself.
func (h *Handler) proxyHuma() func(ctx huma.Context, next func(huma.Context)) {
	check := h.proxy
	return func(ctx huma.Context, next func(huma.Context)) {
		r, w := humago.Unwrap(ctx)

		passed := false
		check(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { passed = true })).ServeHTTP(w, r)
		if passed {
			next(ctx)
		}
	}
}

func writeJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	if err := json.NewEncoder(rw).Encode(body); err != nil {
		slog.Error("activity could not write its response", "err", err)
	}
}

func writeActivityError(rw http.ResponseWriter, status int, code string) {
	writeJSON(rw, status, map[string]string{"error": code})
}

type activityConfig struct {
	ClientID string `json:"clientId"`
	Dev      bool   `json:"dev"`
}

// config tells the page which Discord application to authorize with, and
// whether the dev-only login shortcut exists.
func (h *Handler) config(rw http.ResponseWriter, r *http.Request) {
	writeJSON(rw, http.StatusOK, activityConfig{
		ClientID: h.deps.Config.Discord.App.ClientID,
		Dev:      h.deps.Config.Mode == env.Dev,
	})
}

type tokenRequest struct {
	Code string `json:"code"`
}

type tokenResponse struct {
	AccessToken string `json:"accessToken"`
	Session     string `json:"session"`
}

// noPlayerResponse answers a token exchange for a Discord user who is not
// a player yet: the access token still comes back, so the page can finish
// the SDK handshake, show the welcome screen and start the account with it.
type noPlayerResponse struct {
	Error       string `json:"error"`
	AccessToken string `json:"accessToken"`
}

// token trades the SDK's authorization code for Discord's access token and a
// web session. A Discord user who is not a player yet gets the token and a
// no_player error: the page then offers to begin (see begin).
func (h *Handler) token(rw http.ResponseWriter, r *http.Request) {
	var body tokenRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
		writeActivityError(rw, http.StatusBadRequest, "bad_request")
		return
	}

	accessToken, err := h.oauth.Exchange(r.Context(), body.Code)
	if err != nil {
		slog.Debug("activity token exchange failed", "err", err)
		writeActivityError(rw, http.StatusForbidden, "bad_code")
		return
	}

	user, err := h.oauth.User(r.Context(), accessToken)
	if err != nil {
		slog.Error("activity could not read the Discord user", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}

	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, user.ID)).Single(r.Context())
	if err != nil {
		if models.IsNotFound(err) {
			writeJSON(rw, http.StatusNotFound, noPlayerResponse{Error: "no_player", AccessToken: accessToken})
			return
		}
		slog.Error("activity could not load the player", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}

	if player.Suspended(time.Now()) {
		writeActivityError(rw, http.StatusForbidden, "suspended")
		return
	}

	session, err := websession.CreateSession(r.Context(), h.deps.DB, player.ID)
	if err != nil {
		slog.Error("activity could not create the session", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}

	writeJSON(rw, http.StatusOK, tokenResponse{AccessToken: accessToken, Session: session})
}

type devLoginRequest struct {
	PlayerID string `json:"playerId"`
}

type devLoginResponse struct {
	Session string `json:"session"`
}

// devLogin mints a session for an existing player. The route only exists in
// dev mode, to test the Activity from a plain browser.
func (h *Handler) devLogin(rw http.ResponseWriter, r *http.Request) {
	var body devLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PlayerID == "" {
		writeActivityError(rw, http.StatusBadRequest, "bad_request")
		return
	}

	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, body.PlayerID)).Single(r.Context())
	if err != nil {
		if models.IsNotFound(err) {
			writeActivityError(rw, http.StatusNotFound, "no_player")
			return
		}
		slog.Error("activity dev-login could not load the player", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}

	if player.Suspended(time.Now()) {
		writeActivityError(rw, http.StatusForbidden, "suspended")
		return
	}

	session, err := websession.CreateSession(r.Context(), h.deps.DB, player.ID)
	if err != nil {
		slog.Error("activity dev-login could not create the session", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}

	writeJSON(rw, http.StatusOK, devLoginResponse{Session: session})
}

type activitySelectedCard struct {
	ID       string `json:"id"`
	CardType string `json:"cardType"`
	Name     string `json:"name"`
	Level    int64  `json:"level"`
}

type activityMe struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	SelectedCard *activitySelectedCard `json:"selectedCard"`
	// FirstSteps is Home's getting started list, null once the player is
	// past it (see firstSteps).
	FirstSteps *firstSteps `json:"firstSteps"`
}

type meOutput struct {
	Body activityMe
}

// me tells the page who is playing and with which card. The card is the
// selected one, or none yet.
func (h *Handler) me(ctx context.Context, _ *struct{}) (*meOutput, error) {
	session := websession.GetSessionFromContext(ctx)

	playerID, err := snowflake.Parse(session.PlayerID)
	if err != nil {
		slog.Error("activity me: the session's player id is not a snowflake", "player", session.PlayerID)
		return nil, api.InternalError("could not load the player")
	}

	player, err := h.deps.DB.LoadPlayer(ctx, playerID, models.WithSelectedCard)
	if err != nil {
		slog.Error("activity me: could not load the player", "err", err)
		return nil, api.InternalError("could not load the player")
	}

	me := activityMe{ID: player.ID, Name: player.Username}
	if player.SelectedCard != nil {
		me.SelectedCard = &activitySelectedCard{
			ID:       player.SelectedCard.ID.String(),
			CardType: player.SelectedCard.CardType,
			Name:     player.SelectedCard.Type.Name,
			Level:    player.SelectedCard.Level,
		}
	}
	steps, err := h.firstSteps(ctx, player, time.Now())
	if err != nil {
		slog.Error("activity me: could not read the first steps", "err", err)
		return nil, api.InternalError("could not load the player")
	}
	me.FirstSteps = steps
	return &meOutput{Body: me}, nil
}

type launchInput struct {
	Instance string `query:"instance" maxLength:"64"`
}

// gameLaunch is the game a launch opens: its kind (dungeon, duel, grimm or
// arena) and the run, duel, fight or arena id.
type gameLaunch struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type launchOutput struct {
	Body struct {
		Launch *gameLaunch `json:"launch"`
	}
}

// launch says which game a dungeon, duel, arena or grimm launch of this instance
// opens, once: the Activity opens that game ahead of the order it uses
// without a launch. It answers null when no game launch is pending.
func (h *Handler) launch(ctx context.Context, in *launchInput) (*launchOutput, error) {
	session := websession.GetSessionFromContext(ctx)

	l, err := h.deps.DB.TakeLaunch(ctx, in.Instance, session.PlayerID, models.GameLaunches...)
	if err != nil {
		slog.Error("activity launch: could not read the launch", "err", err)
		return nil, api.InternalError("could not read the launch")
	}
	out := &launchOutput{}
	if l != nil && l.GameID != nil {
		out.Body.Launch = &gameLaunch{Kind: l.Kind, ID: l.GameID.String()}
	}
	return out, nil
}
