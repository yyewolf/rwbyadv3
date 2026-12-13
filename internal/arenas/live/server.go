package live

import (
	"net/http"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/discordproxy"
	"github.com/yyewolf/rwbyadv3/internal/env"
)

// NewStandaloneServer serves the arena hub without the web app: the same
// /apis/arena/ws route behind the Discord proxy check, plus /healthz for
// the deployment's probes. The server does not listen yet; the caller
// serves it and stops the hub when it ends. Sessions are rows in the
// shared database, so a token the web module issued works here too.
func NewStandaloneServer(addr string, hub *Hub, cfg *env.Config) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})

	mux.Handle("GET /apis/arena/ws", discordproxy.RequireProxy(cfg)(hub.Handler()))
	mux.Handle("GET /apis/arena/state", discordproxy.RequireProxy(cfg)(hub.StateHandler()))

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
}
