package web

import (
	"net/http"

	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

type Option func(a *WebApp)

func WithConfig(config *env.Config) Option {
	return func(a *WebApp) {
		a.config = config
	}
}

func WithApp(app interfaces.App) Option {
	return func(a *WebApp) {
		a.app = app
		a.config = app.Config()
	}
}

// WithMux serves the web app on mux instead of a new one.
func WithMux(mux *http.ServeMux) Option {
	return func(a *WebApp) {
		a.Mux = mux
	}
}
