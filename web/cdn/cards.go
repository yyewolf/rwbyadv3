package cdn

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
)

// newCardsHandler serves card images from fsys (cards/img). A variant without
// its own image, such as blake-belladonna/xmas, gets the nearest one up its
// folders, as cards.GetImageURI does for Discord: the web builds
// /cdn/cards/<card type>/icon.webp straight from the card's id.
func newCardsHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	// Embedded files have no modification time, so the ETag, a hash of the
	// file, is what lets a client revalidate with a 304.
	var etags sync.Map
	etag := func(name string) string {
		if v, ok := etags.Load(name); ok {
			return v.(string)
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return ""
		}
		sum := sha256.Sum256(data)
		tag := `"` + hex.EncodeToString(sum[:8]) + `"`
		etags.Store(name, tag)
		return tag
	}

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
				if tag := etag(candidate); tag != "" {
					w.Header().Set("ETag", tag)
				}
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
