package dungeons

import (
	"io/fs"
	"net/http"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
	"github.com/yyewolf/rwbyadv3/web/cdn"
)

// NewDungeonsHandler serves the dungeon game under prefix: its files on mux,
// its API on humaAPI.
func NewDungeonsHandler(app interfaces.App, humaAPI huma.API, mux *http.ServeMux, prefix string) {
	files, err := fs.Sub(rwbyadv3.GetDungeonFS(), "dungeons/dist")
	if app.Config().Mode == "dev" {
		files, err = fs.Sub(os.DirFS("."), "dungeons/dist")
	}
	if err != nil {
		panic(err)
	}

	var static http.Handler = http.StripPrefix(prefix+"/static", http.FileServerFS(files))
	if app.Config().Mode != "dev" {
		static = cdn.Cached(static)
	}
	mux.Handle("GET "+prefix+"/static/", static)

	g := huma.NewGroup(humaAPI, prefix+"/api")
	requireAuth := func(o *huma.Operation) {
		o.Tags = []string{"Dungeons"}
		o.Middlewares = huma.Middlewares{auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectDungeons, "dungeonId"))}
		o.Security = discord.SessionSecurity
	}

	// huma.Get(g, "/dungeon", GetDebugMap(app))
	huma.Get(g, "/dungeon/{dungeonId}", GetDungeon(app), requireAuth)
	huma.Post(g, "/dungeon/{dungeonId}/end", EndDungeon(app), requireAuth)
}
