package discord

import (
	"net/http"

	"github.com/yyewolf/rwbyadv3/web/landing"
)

// ErrorPage redirects to the landing error page with the appropriate error type
func ErrorPage(w http.ResponseWriter, r *http.Request, code int) {
	landing.ErrorPage(w, r, errorType(code))
}

func errorType(code int) string {
	switch code {
	case http.StatusNotFound:
		return landing.ErrorNotFound
	case http.StatusForbidden:
		return landing.ErrorForbidden
	case http.StatusUnauthorized:
		return landing.ErrorUnauthorized
	case http.StatusInternalServerError:
		return landing.ErrorInternal
	default:
		return landing.ErrorAuthentication
	}
}
