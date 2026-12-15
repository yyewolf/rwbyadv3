package cdn

import (
	"io/fs"
	"net/http"
	"strings"
)

// newSfxHandler serves the rendered sound set (media/sfx, a private submodule).
// File names carry a content hash, so they are cached for a year; index.json
// names them and is revalidated on every visit. Without the submodule the set
// is empty and every request is a 404: the client stays silent.
func newSfxHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=31536000")
		}
		// The scratch image has no mime.types and Go's built-in table lacks .mp3.
		if strings.HasSuffix(r.URL.Path, ".mp3") {
			w.Header().Set("Content-Type", "audio/mpeg")
		}
		files.ServeHTTP(w, r)
	})
}
