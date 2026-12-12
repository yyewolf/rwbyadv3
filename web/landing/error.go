package landing

import (
	"fmt"
	"net/http"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// Predefined error types
const (
	ErrorNotFound        = "404"
	ErrorForbidden       = "403"
	ErrorUnauthorized    = "401"
	ErrorInternal        = "500"
	ErrorDungeonNotFound = "dungeon_not_found"
	ErrorAuthentication  = "auth_error"
	ErrorGithubStar      = "github_star_error"
	ErrorTrade           = "trade_error"
	ErrorMarket          = "market_error"
)

func errorPageURL(errorType string) string {
	return fmt.Sprintf("/landing/error/?error=%s", errorType)
}

// ErrorPage redirects to the landing error page with the specified error code
func ErrorPage(w http.ResponseWriter, r *http.Request, errorType string) {
	http.Redirect(w, r, errorPageURL(errorType), http.StatusFound)
}

// APIErrorPage is an API error sending the client to the landing error page
// with the specified error code
func APIErrorPage(errorType string) error {
	return api.Redirect(errorPageURL(errorType))
}
