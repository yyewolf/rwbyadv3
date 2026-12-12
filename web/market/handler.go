package market

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/web/market/api"
)

// NewMarketHandler serves the market under prefix.
func NewMarketHandler(deps *deps.Deps, humaAPI huma.API, mux *http.ServeMux, prefix string) {
	api.RegisterAPIRoutes(deps, humaAPI, mux, prefix)
}
