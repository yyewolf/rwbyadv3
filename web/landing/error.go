package landing

import (
	"net/http"
)

// Predefined error types
const (
	ErrorNotFound       = "404"
	ErrorForbidden      = "403"
	ErrorUnauthorized   = "401"
	ErrorInternal       = "500"
	ErrorAuthentication = "auth_error"
	ErrorGithubStar     = "github_star_error"
	ErrorGithubAccount  = "github_account_error"
	ErrorTrade          = "trade_error"
	ErrorMarket         = "market_error"
)

// ErrorPage redirects to the landing error page with the specified error code
func ErrorPage(w http.ResponseWriter, r *http.Request, errorType string) {
	http.Redirect(w, r, "/landing/error/?error="+errorType, http.StatusFound)
}
