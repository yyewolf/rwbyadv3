package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// sessionHandler tells the site who is logged in and logs them out.
type sessionHandler struct {
	db *models.DB
}

// MeInput reads the web session cookie. A missing cookie is no error: the
// answer is then "nobody".
type MeInput struct {
	Session string `cookie:"session"`
}

// MeView is the logged in player, as the site's header shows them.
type MeView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MeOutput holds the logged in player, null when nobody is.
type MeOutput struct {
	Player *MeView `json:"player"`
}

// NewSessionHandler serves GET /apis/auth/me and GET /auth/logout.
func NewSessionHandler(deps *deps.Deps, humaAPI huma.API, mux *http.ServeMux) {
	h := &sessionHandler{db: deps.DB}

	huma.Get(humaAPI, "/apis/auth/me", h.Me, func(o *huma.Operation) {
		o.Tags = []string{"Auth"}
		o.Summary = "The logged in player, or null"
	})
	mux.HandleFunc("GET /auth/logout", h.Logout)
}

// Me answers the player the session cookie belongs to, or null when there is
// no live session. It never asks for a login: the header only shows state.
func (h *sessionHandler) Me(ctx context.Context, in *MeInput) (*api.Output[MeOutput], error) {
	if in.Session == "" {
		return api.OK(MeOutput{}), nil
	}
	session, err := h.db.Cookies.
		Where(
			ant.Gt(&models.Cookies.ExpiresAt, time.Now()),
			ant.Eq(&models.Cookies.ID, in.Session),
		).
		IncludeOne(&models.Cookies.Player).
		Single(ctx)
	if models.IsNotFound(err) {
		return api.OK(MeOutput{}), nil
	}
	if err != nil {
		slog.Error("error finding session", "err", err)
		return nil, api.InternalError("Failed to read the session")
	}

	me := &MeView{ID: session.PlayerID}
	if session.Player != nil {
		me.Name = session.Player.Username
	}
	return api.OK(MeOutput{Player: me}), nil
}

// Logout ends the session: its row goes, the cookie is cleared, and the
// browser returns to ?to=, a path on this site, or to the market.
func (h *sessionHandler) Logout(rw http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("session"); err == nil && cookie.Value != "" {
		if _, err := h.db.Cookies.Where(ant.Eq(&models.Cookies.ID, cookie.Value)).Delete(r.Context()); err != nil {
			slog.Error("error deleting session", "err", err)
		}
	}

	http.SetCookie(rw, &http.Cookie{
		Name:     "session",
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(rw, r, logoutTarget(r.URL.Query().Get("to")), http.StatusFound)
}

// logoutTarget is where a logout returns to: to when it is a path on this
// site, the market otherwise. It refuses "//host" and "/\host", which
// browsers read as another site.
func logoutTarget(to string) string {
	if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || strings.HasPrefix(to, "/\\") {
		return "/market/"
	}
	return to
}
