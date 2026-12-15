package cdn

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

var sfxSet = fstest.MapFS{
	"index.json":                  {Data: []byte(`{"v":1,"sounds":{}}`)},
	"boxes/jingle-1.abcdef12.mp3": {Data: []byte("ID3")},
}

// The index names the hashed files: it must be re-read on every visit, or a
// re-rendered sound never reaches players.
func TestSfxIndexIsNotCached(t *testing.T) {
	rec := get(t, newSfxHandler(sfxSet), "/index.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q, want no-cache", got)
	}
}

func TestSfxFileIsCachedForAYear(t *testing.T) {
	rec := get(t, newSfxHandler(sfxSet), "/boxes/jingle-1.abcdef12.mp3")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000" {
		t.Errorf("Cache-Control %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Errorf("Content-Type %q, want audio/mpeg", got)
	}
}

// A clone without access to the private set still builds and serves: just nothing.
func TestSfxMissingIs404(t *testing.T) {
	rec := get(t, newSfxHandler(fstest.MapFS{}), "/index.json")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
}
