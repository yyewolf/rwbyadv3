package web

import (
	"net/http"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
)

type Option func(a *WebApp)

func WithConfig(config *env.Config) Option {
	return func(a *WebApp) {
		a.config = config
	}
}

func WithDeps(deps *deps.Deps) Option {
	return func(a *WebApp) {
		a.deps = deps
		a.config = deps.Config
	}
}

// WithMux serves the web app on mux instead of a new one.
func WithMux(mux *http.ServeMux) Option {
	return func(a *WebApp) {
		a.Mux = mux
	}
}
