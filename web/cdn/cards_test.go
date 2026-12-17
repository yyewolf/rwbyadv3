package cdn

import (
	"net/http"
	"testing"
	"testing/fstest"
)

var cardImages = fstest.MapFS{
	"blake-belladonna/icon.webp":  {Data: []byte("blake")},
	"blake-belladonna/battle.png": {Data: []byte("blake-battle")},
	"ruby/icon.webp":              {Data: []byte("ruby")},
	"ruby/summer/icon.webp":       {Data: []byte("ruby-summer")},
}

func TestCardImageServesItsOwn(t *testing.T) {
	rec := get(t, newCardsHandler(cardImages), "/ruby/summer/icon.webp")
	if rec.Code != http.StatusOK || rec.Body.String() != "ruby-summer" {
		t.Fatalf("status %d body %q, want the summer art", rec.Code, rec.Body.String())
	}
}

// A variant without its own art shows its base card's, as /info does: the web
// builds /cdn/cards/<card type>/... straight from the card's id.
func TestCardVariantFallsBackToItsBase(t *testing.T) {
	for path, want := range map[string]string{
		"/blake-belladonna/xmas/icon.webp":  "blake",
		"/blake-belladonna/xmas/battle.png": "blake-battle",
	} {
		rec := get(t, newCardsHandler(cardImages), path)
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("%s: status %d body %q, want %q", path, rec.Code, rec.Body.String(), want)
		}
	}
}

func TestCardImageMissingEverywhereIs404(t *testing.T) {
	for _, path := range []string{"/nobody/icon.webp", "/blake-belladonna/xmas/other.png", "/../secret.png"} {
		if rec := get(t, newCardsHandler(cardImages), path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, rec.Code)
		}
	}
}
