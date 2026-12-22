package activity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/onboarding"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

type beginRequest struct {
	AccessToken string `json:"accessToken"`
}

type beginResponse struct {
	Session string `json:"session"`
	// WelcomeBack is the veteran welcome-back text when the start claimed
	// a pack, "" otherwise.
	WelcomeBack string `json:"welcomeBack"`
}

// begin starts the adventure of the Discord user an access token belongs
// to, from the Activity's welcome screen: the same account /begin creates,
// then a session for it. A user who already has a player (they ran /begin
// meanwhile) just gets the session.
func (h *Handler) begin(rw http.ResponseWriter, r *http.Request) {
	var body beginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AccessToken == "" {
		writeActivityError(rw, http.StatusBadRequest, "bad_request")
		return
	}

	user, err := h.oauth.User(r.Context(), body.AccessToken)
	if err != nil {
		slog.Debug("activity begin: the access token names no user", "err", err)
		writeActivityError(rw, http.StatusForbidden, "bad_token")
		return
	}
	h.startPlayer(rw, r.Context(), user)
}

type devBeginRequest struct {
	PlayerID string `json:"playerId"`
}

// devBegin starts a player for any id, as if its Discord user had pressed
// Begin. The route only exists in dev mode, to test the welcome screen from
// a plain browser.
func (h *Handler) devBegin(rw http.ResponseWriter, r *http.Request) {
	var body devBeginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PlayerID == "" {
		writeActivityError(rw, http.StatusBadRequest, "bad_request")
		return
	}
	h.startPlayer(rw, r.Context(), OAuthUser{ID: body.PlayerID, Username: "dev-" + body.PlayerID})
}

// startPlayer creates the player when there is none, then answers with a
// session for it.
func (h *Handler) startPlayer(rw http.ResponseWriter, ctx context.Context, user OAuthUser) {
	var out beginResponse
	res, err := onboarding.Begin(ctx, h.deps.DB, user.ID, user.Username, onboarding.ViaActivity, cards.Cards, time.Now())
	switch {
	case errors.Is(err, onboarding.ErrExists):
	case err != nil:
		slog.Error("activity begin: could not create the player", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	case res.Claim != nil:
		out.WelcomeBack = veterans.WelcomeBack(res.Claim)
	}

	session, err := websession.CreateSession(ctx, h.deps.DB, user.ID)
	if err != nil {
		slog.Error("activity begin: could not create the session", "err", err)
		writeActivityError(rw, http.StatusInternalServerError, "internal")
		return
	}
	out.Session = session
	writeJSON(rw, http.StatusOK, out)
}

// firstStepsWindow is how long after their start a player sees Home's
// getting started list. Older players found their way already.
const firstStepsWindow = 14 * 24 * time.Hour

// firstSteps is Home's getting started list: each step done or not. Every
// step is read from what the player owns or played, so it ticks itself off
// wherever they did it, the Activity or a command.
type firstSteps struct {
	// Box: the first box is open, the player owns a card.
	Box bool `json:"box"`
	// Grimm: a solo Grimm fight was started.
	Grimm bool `json:"grimm"`
	// Dungeon: a real dungeon run was started.
	Dungeon bool `json:"dungeon"`
	// Mission: a card went on a mission or a hunt.
	Mission bool `json:"mission"`
}

func (s firstSteps) done() bool {
	return s.Box && s.Grimm && s.Dungeon && s.Mission
}

// firstSteps reads the player's getting started list: nil for a player
// who hid it, past the window or with every step done.
func (h *Handler) firstSteps(ctx context.Context, player *models.Player, now time.Time) (*firstSteps, error) {
	if player.FirstStepsHidden || now.Sub(player.CreatedAt) > firstStepsWindow {
		return nil, nil
	}
	db := h.deps.DB
	var s firstSteps
	var err error
	s.Box = player.SelectedCardID != nil
	if !s.Box {
		if s.Box, err = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, player.ID)).Exists(ctx); err != nil {
			return nil, err
		}
	}
	if s.Grimm, err = db.PveFights.Where(
		ant.Eq(&models.PveFights.PlayerID, player.ID),
		ant.Eq(&models.PveFights.Kind, models.PveKindSolo),
	).Exists(ctx); err != nil {
		return nil, err
	}
	if s.Dungeon, err = db.Dungeons.Where(ant.Eq(&models.Dungeons.PlayerID, player.ID)).Exists(ctx); err != nil {
		return nil, err
	}
	if s.Mission, err = db.Expeditions.Where(ant.Eq(&models.Expeditions.PlayerID, player.ID)).Exists(ctx); err != nil {
		return nil, err
	}
	if s.done() {
		return nil, nil
	}
	return &s, nil
}

// registerFirstSteps adds the getting started list's Hide.
func (h *Handler) registerFirstSteps(g huma.API, requireAuth func(o *huma.Operation)) {
	huma.Post(g, "/first-steps/hide", h.hideFirstSteps, requireAuth)
}

type hideFirstStepsOutput struct {
	Body struct {
		Hidden bool `json:"hidden"`
	}
}

// hideFirstSteps hides the getting started list for good, on every device:
// /me answers no list for the player from now on.
func (h *Handler) hideFirstSteps(ctx context.Context, _ *struct{}) (*hideFirstStepsOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID
	if err := h.deps.DB.UpdatePlayer(ctx, playerID, ant.Set(&models.Players.FirstStepsHidden, true)); err != nil {
		slog.Error("activity first steps: could not hide the list", "err", err)
		return nil, api.InternalError("could not hide the list")
	}
	out := &hideFirstStepsOutput{}
	out.Body.Hidden = true
	return out, nil
}
