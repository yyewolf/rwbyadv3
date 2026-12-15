package cdn

import (
	"io/fs"
	"net/http"

	"github.com/yyewolf/rwbyadv3"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// Cached lets clients keep what next serves for a year.
func Cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		next.ServeHTTP(w, r)
	})
}

// NewCDNHandler serves the card images and the sound set under prefix.
func NewCDNHandler(deps *deps.Deps, mux *http.ServeMux, prefix string) {
	cards, err := fs.Sub(rwbyadv3.GetCardFS(), "cards/img")
	if err != nil {
		panic(err)
	}

	mux.Handle("GET "+prefix+"/cards/", Cached(http.StripPrefix(prefix+"/cards", http.FileServerFS(cards))))

	sfx, err := fs.Sub(rwbyadv3.GetMediaFS(), "media/sfx")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET "+prefix+"/sfx/", http.StripPrefix(prefix+"/sfx", newSfxHandler(sfx)))
}
