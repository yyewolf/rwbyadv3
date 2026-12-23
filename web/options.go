package web

import (
	"net/http"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/live"
	"github.com/yyewolf/rwbyadv3/internal/pve"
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

// WithHub mounts an arena fight hub the game module built, instead of the
// web app having one of its own. Without it the web app serves no arena
// socket: the game module runs the fights, wherever it is.
func WithHub(hub *live.Hub) Option {
	return func(a *WebApp) {
		a.hub = hub
	}
}

// WithGrimm gives the Activity the engine of its solo Grimm fights.
func WithGrimm(e *pve.Engine) Option {
	return func(a *WebApp) {
		a.grimm = e
	}
}
