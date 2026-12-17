package cdn

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// newCardsHandler serves card images from fsys (cards/img). A variant without
// its own image, such as blake-belladonna/xmas, gets the nearest one up its
// folders, as cards.GetImageURI does for Discord: the web builds
// /cdn/cards/<card type>/icon.webp straight from the card's id.
func newCardsHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "" || strings.HasSuffix(r.URL.Path, "/") || !fs.ValidPath(p) {
			files.ServeHTTP(w, r)
			return
		}

		file := path.Base(p)
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			candidate := path.Join(dir, file)
			if info, err := fs.Stat(fsys, candidate); err == nil && !info.IsDir() {
				http.ServeFileFS(w, r, fsys, candidate)
				return
			}
			if dir == "." {
				break
			}
		}

		http.NotFound(w, r)
	})
}
