package live

import (
	"context"
	"net/http"
	"os"
	"testing"
)

// previewStore signs anyone in: the session they send is the card they play.
type previewStore struct{ Store }

func (previewStore) SessionPlayer(_ context.Context, session string) (string, error) {
	return session, nil
}

func (previewStore) Fighter(_ context.Context, player string) (Fighter, error) {
	return fighter(player, player), nil
}

// TestPreviewServer serves the practice modes to www's /activity/live-preview/,
// which says how to run the two together. It is skipped unless LIVE_PREVIEW
// names the address to listen on.
func TestPreviewServer(t *testing.T) {
	addr := os.Getenv("LIVE_PREVIEW")
	if addr == "" {
		t.Skip("LIVE_PREVIEW is not set")
	}
	loadCards(t)
	mux := http.NewServeMux()
	mux.Handle("GET /apis/arena/ws", NewHub(previewStore{}, HubOptions{}).Handler())
	t.Fatal(http.ListenAndServe(addr, mux))
}
