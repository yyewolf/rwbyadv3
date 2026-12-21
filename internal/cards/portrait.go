package cards

import (
	"bytes"
	"image/png"
	"io"

	"github.com/yyewolf/rwbyadv3/internal/banner"
)

// PortraitSize is the side of the portraits sent to Discord.
const PortraitSize = 320

// Portrait draws a card's cutout art standing in its rarity's light, as a
// PNG for a Discord attachment. The art file is the same transparent cutout
// for every rarity; the backdrop is drawn here.
func Portrait(cardType string, rarity int) (io.Reader, error) {
	r, err := GetEmbeddableImage(cardType, "battle", "png")
	if err != nil {
		return nil, err
	}
	art, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, banner.Portrait(art, banner.RarityColor(rarity), PortraitSize)); err != nil {
		return nil, err
	}
	return &buf, nil
}
