package cards

import (
	"io/fs"
	"path"
	"testing"
	"time"
)

// within fails the test if f does not return in time: the image lookups once
// looped forever on a card with no image.
func within(t *testing.T, f func()) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not return")
	}
}

func TestImageLookupMissingCard(t *testing.T) {
	within(t, func() {
		if _, err := GetEmbeddableImage("no-such-card", "battle", "png"); err == nil {
			t.Error("GetEmbeddableImage: want an error")
		}
	})
	within(t, func() {
		if _, err := GetImageURI("no-such-card", "icon", "webp"); err == nil {
			t.Error("GetImageURI: want an error")
		}
	})
}

func TestImageLookupFallsBackToParent(t *testing.T) {
	within(t, func() {
		if _, err := GetEmbeddableImage("ruby/no-such-variant", "battle", "png"); err != nil {
			t.Errorf("GetEmbeddableImage: %v", err)
		}

		uri, err := GetImageURI("ruby/no-such-variant", "icon", "webp")
		if err != nil || uri != "/cdn/cards/ruby/icon.webp" {
			t.Errorf("GetImageURI: got %q, %v", uri, err)
		}

		uri, err = GetImageURI("ruby", "icon", "webp")
		if err != nil || uri != "/cdn/cards/ruby/icon.webp" {
			t.Errorf("GetImageURI: got %q, %v", uri, err)
		}
	})
}

func TestCheckImages(t *testing.T) {
	ok := map[string]*Card{"ruby": {ID: "ruby"}, "adam": {ID: "adam"}}
	if err := CheckImages(ok); err != nil {
		t.Errorf("cards with images: %v", err)
	}

	missing := map[string]*Card{"ruby": {ID: "ruby"}, "no-such-card": {ID: "no-such-card"}}
	if err := CheckImages(missing); err == nil {
		t.Error("a card without images: want an error")
	}
}

func TestRealCardsHaveImages(t *testing.T) {
	real, err := LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckImages(real); err != nil {
		t.Error(err)
	}
}

// TestIconThumbnailsArePaired guards the web's hidpi sharpness: GameCard
// offers icon@2x.webp through a srcset, and a browser that picks a missing
// candidate shows a broken image instead of falling back to icon.webp. A new
// card imported without the pair fails here; tools/art/normalize.py --icons
// writes the missing half from the shipped battle.png.
func TestIconThumbnailsArePaired(t *testing.T) {
	err := fs.WalkDir(CardFS, imageRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "icon.webp" {
			return nil
		}
		two, err := fs.Stat(CardFS, path.Join(path.Dir(p), "icon@2x.webp"))
		if err != nil {
			t.Errorf("%s: no icon@2x.webp beside it", p)
			return nil
		}
		if two.Size() == 0 {
			t.Errorf("%s: icon@2x.webp is empty", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
