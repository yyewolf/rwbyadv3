package cards

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/yyewolf/rwbyadv3"
)

var CardFS = rwbyadv3.GetCardFS()

const imageRoot = "cards/img"

// imagePath finds a card's image: the card's own, else the nearest one up its
// folders, so a variant such as ruby/summer falls back to ruby's. It stops at
// imageRoot, whose own image, if any, is the last fallback.
func imagePath(cardType string, imageType string, format string) (string, error) {
	file := imageType + "." + format

	dir := path.Join(imageRoot, cardType)
	if !strings.HasPrefix(dir+"/", imageRoot+"/") {
		return "", fmt.Errorf("card %q: invalid card type", cardType)
	}

	for {
		p := path.Join(dir, file)
		if _, err := fs.Stat(CardFS, p); err == nil {
			return p, nil
		}
		if dir == imageRoot {
			return "", fmt.Errorf("card %q: no %s image: %w", cardType, file, fs.ErrNotExist)
		}
		dir = path.Dir(dir)
	}
}

func GetEmbeddableImage(cardType string, imageType string, format string) (io.Reader, error) {
	p, err := imagePath(cardType, imageType, format)
	if err != nil {
		return nil, err
	}

	data, err := CardFS.ReadFile(p)
	if err != nil {
		return nil, err
	}

	return bytes.NewBuffer(data), nil
}

func GetImageURI(cardType string, imageType string, format string) (string, error) {
	p, err := imagePath(cardType, imageType, format)
	if err != nil {
		return "", err
	}

	// URI is /cdn/cards/<path under imageRoot>
	return "/cdn/cards/" + strings.TrimPrefix(p, imageRoot+"/"), nil
}

func MustGetImageURI(cardType string, imageType string, format string) string {
	uri, err := GetImageURI(cardType, imageType, format)
	if err != nil {
		slog.Error(fmt.Sprintf("Could not find image (%s, %s, %s)", cardType, imageType, format))
		os.Exit(1)
	}

	return uri
}

// requiredImages are the images every card must resolve, its own or a parent's:
// the battle art in Discord embeds and the icon on the web.
var requiredImages = [][2]string{{"battle", "png"}, {"icon", "webp"}}

// CheckImages reports every card missing a required image. The bot runs it at
// startup, since a card without them cannot be shown.
func CheckImages(cards map[string]*Card) error {
	var errs []error

	for _, id := range slices.Sorted(maps.Keys(cards)) {
		for _, img := range requiredImages {
			if _, err := imagePath(id, img[0], img[1]); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}
