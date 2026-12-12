package auth

import (
	"net/http"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	"github.com/yyewolf/rwbyadv3/web/auth/github"
)

var (
	DiscordHandler *discord.DiscordAuthHandler
)

// NewAuthHandler serves the OAuth flows under /auth.
func NewAuthHandler(deps *deps.Deps, mux *http.ServeMux) {
	github.NewGithubAuthHandler(deps, mux, "/auth/github")
	DiscordHandler = discord.NewDiscordAuthHandler(deps, mux, "/auth/discord")

	mux.HandleFunc("GET /auth/discord", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/auth/discord/", http.StatusFound)
	})
	mux.HandleFunc("GET /auth/github", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/auth/github/", http.StatusFound)
	})
}
