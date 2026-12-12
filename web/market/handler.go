package market

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/web/market/api"
)

// NewMarketHandler serves the market under prefix.
func NewMarketHandler(app interfaces.App, humaAPI huma.API, mux *http.ServeMux, prefix string) {
	api.RegisterAPIRoutes(app, humaAPI, mux, prefix)
}
