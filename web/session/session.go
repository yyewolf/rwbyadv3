package session

import (
	"context"
	"errors"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func GetRedirectForW(w string) (redirectUri string, err error) {
	switch w {
	case "main":
		redirectUri = "/"
	default:
		return "", errors.New("invalid redirect")
	}

	return redirectUri, nil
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
