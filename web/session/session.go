package session

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func GetRedirectForW(w string) (redirectUri string, err error) {
	switch w {
	case "main":
		redirectUri = "/"
	case "admin":
		redirectUri = "/admin/monitoring/"
	default:
		return "", errors.New("invalid redirect")
	}

	return redirectUri, nil
}

// CreateSession mints a new 7-day session for the player: a Cookie row like
// the web login creates. Its id is the bearer token the Activity sends.
func CreateSession(ctx context.Context, db *models.DB, playerID string) (string, error) {
	id := GenerateNewCookieId()

	err := db.Cookies.Insert(ctx, &models.Cookie{
		ID:        id,
		PlayerID:  playerID,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	})
	if err != nil {
		return "", err
	}

	return id, nil
}

// SessionID reads a request's session: the Authorization bearer token when
// one is sent — the Activity's iframe holds no cookies — else the web
// session cookie, else "".
func SessionID(r *http.Request) string {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		token = strings.TrimSpace(token)
		if token != "" {
			return token
		}
	}

	if cookie, err := r.Cookie("session"); err == nil {
		return cookie.Value
	}
	return ""
}

type sessionKey struct{}

// WithSession is ctx carrying the session of the logged in player.
func WithSession(ctx context.Context, session *models.Cookie) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// GetSessionFromContext is the session WithSession put in ctx.
func GetSessionFromContext(ctx context.Context) *models.Cookie {
	return ctx.Value(sessionKey{}).(*models.Cookie)
}
