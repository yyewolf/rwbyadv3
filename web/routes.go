package web

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/yyewolf/rwbyadv3"
	"github.com/yyewolf/rwbyadv3/web/boxes"
	"github.com/yyewolf/rwbyadv3/web/trades"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/discordproxy"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/live"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/web/activity"
	webadmin "github.com/yyewolf/rwbyadv3/web/admin"
	adminmonitoring "github.com/yyewolf/rwbyadv3/web/admin/monitoring"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	"github.com/yyewolf/rwbyadv3/web/cdn"
	"github.com/yyewolf/rwbyadv3/web/hunt"
	"github.com/yyewolf/rwbyadv3/web/market"
	"github.com/yyewolf/rwbyadv3/web/stats"
	"github.com/yyewolf/rwbyadv3/web/topgg"
)

type WebApp struct {
	deps   *deps.Deps
	config *env.Config
	server *http.Server
	// stop ends whatever survived the shutdown grace period.
	stop context.CancelFunc

	// streams is the context of the event streams. Stop cancels it to end
	// them: they never go idle, so a graceful Shutdown could not.
	streams     context.Context
	stopStreams context.CancelFunc

	// Mux routes every request: the API operations, and the pages and files
	// beside them.
	Mux *http.ServeMux
	// API is the documented JSON API, served on Mux.
	API huma.API

	// hub runs the arena's practice fights; Stop ends its rooms.
	hub *live.Hub
	// grimm runs the solo Grimm fights the Activity starts.
	grimm *pve.Engine
}

func NewWebApp(opts ...Option) *WebApp {
	var app = &WebApp{}

	for _, opt := range opts {
		opt(app)
	}

	if app.Mux == nil {
		app.Mux = http.NewServeMux()
	}

	app.API = humago.New(app.Mux, apiConfig())

	app.RegisterRoutes()

	ctx, stop := context.WithCancel(context.Background())
	app.stop = stop

	streams, stopStreams := context.WithCancel(context.Background())
	app.streams, app.stopStreams = streams, stopStreams

	app.server = &http.Server{
		Addr:              ":" + app.config.Web.Port,
		Handler:           app.withStreams(app.Mux),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	return app
}

// withStreams serves requests, giving the event streams a context that
// follows the request's own cancellation, so a client that left ends its
// stream. Stop cancels the streams context besides: the streams never go
// idle, so a graceful Shutdown alone would never end them. Every other
// request keeps the server's base context.
func (w *WebApp) withStreams(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sse") {
			// Derived from the request's own context: replacing it, as this
			// used to, would cut the request off from its client. The
			// streams context is read here rather than captured, because
			// the server is built after RegisterRoutes set it.
			ctx, cancel := context.WithCancel(r.Context())
			stop := context.AfterFunc(w.streams, cancel)
			defer cancel()
			defer stop()
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(rw, r)
	})
}

// apiConfig documents the API at /apis/docs. Responses keep the shape the
// frontend reads: no $schema field added to them.
func apiConfig() huma.Config {
	config := huma.DefaultConfig("RWBY Adventures", "3.0.0")
	config.CreateHooks = nil
	config.OpenAPIPath = "/apis/openapi"
	config.DocsPath = "/apis/docs"
	config.SchemasPath = "/apis/schemas"
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		discord.SessionSecurityScheme: {
			Type:        "apiKey",
			In:          "cookie",
			Name:        "session",
			Description: "Session set by logging in with Discord at /auth/discord/",
		},
	}
	return config
}

func (w *WebApp) RegisterRoutes() {
	// Auth goes first: the others guard their routes with it.
	auth.NewAuthHandler(w.deps, w.Mux)
	auth.NewSessionHandler(w.deps, w.API, w.Mux)
	market.NewMarketHandler(w.deps, w.API, w.Mux, "/apis/market")
	trades.NewTradesHandler(w.deps, w.API, "/apis/trades")
	boxes.NewBoxesHandler(w.deps, w.API, "/apis/boxes")
	webadmin.NewHandler(w.deps, w.API)
	adminmonitoring.NewHandler(w.deps, w.API)

	// The public stats stream: the pull wall as server-sent events, no
	// login, and one of the contexts withStreams watches.
	stats.NewHandler(w.deps, w.Mux)

	cdn.NewCDNHandler(w.deps, w.Mux, "/cdn")

	hunt.NewHandler(w.deps, w.API)

	topgg.NewTopGgHandler(w.deps, w.API, "/topgg")

	// The Discord Activity's API, behind its proxy signature check.
	activity.NewHandler(w.deps, w.API, w.Mux, activity.NewDiscordOAuth(w.deps), activity.WithGrimm(w.grimm))

	// The arena websocket hub comes from the game module, which mounts it
	// here through WithHub when it shares the process. Without it, the web
	// app serves no arena socket. It sits behind the same proxy check as
	// the Activity API.
	if w.hub != nil {
		w.Mux.Handle("GET /apis/arena/ws", discordproxy.RequireProxy(w.deps.Config)(w.hub.Handler()))
		w.Mux.Handle("GET /apis/arena/state", discordproxy.RequireProxy(w.deps.Config)(w.hub.StateHandler()))
	}

	// The landing's invite button: the running client's application id.
	w.Mux.HandleFunc("GET /invite", w.inviteHandler())

	// Whatever no route takes is a static file of the frontend.
	www, err := fs.Sub(rwbyadv3.GetWwwFS(), "www/build")
	if w.deps.Config.Mode == "dev" {
		www, err = fs.Sub(os.DirFS("."), "www/build-dev")
	}
	if err != nil {
		panic(err)
	}

	wwwHandler := http.FileServerFS(www)
	w.Mux.Handle("/", wwwHandler)

	// Discord opens the Activity at / with a frame_id in the query: send it
	// to the Activity page, keeping the query. Anything else stays the
	// landing page.
	w.Mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("frame_id") {
			http.Redirect(rw, r, "/activity/?"+r.URL.RawQuery, http.StatusFound)
			return
		}
		wwwHandler.ServeHTTP(rw, r)
	})
}

// Start serves the web app until Stop.
func (w *WebApp) Start() error {
	err := w.server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Stop ends the event streams and lets the other requests in flight finish,
// for up to 10 seconds, then stops the web app.
func (w *WebApp) Stop() error {
	// The hub's websockets are hijacked connections the graceful shutdown
	// would not see; end its rooms first.
	if w.hub != nil {
		w.hub.Stop()
	}

	// The streams never go idle: end them first, or Shutdown would wait the
	// whole grace period for them.
	w.stopStreams()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := w.server.Shutdown(ctx)

	// Whatever survived the grace period is done too.
	w.stop()
	return err
}

func RedirectTo(path string) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, path, http.StatusPermanentRedirect)
	}
}
