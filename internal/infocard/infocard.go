// Package infocard draws the /info banner: a card's battle art, its name,
// level and XP, its stats and its credits, in the design system's colors
// and faces (design/core). The paint and faces live in internal/banner.
package infocard

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/banner"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Size of the banner. It is sent with the card's action buttons: Discord
// scales it to the chat's width, and 1000x480 stays sharp at that size.
const (
	Width  = 1000
	Height = 480
)

// Tile is one number of the banner: a label above a value. Small drops to
// the caption face, for values too long for the value face.
type Tile struct {
	Label string
	Value string
	Small bool
}

// Info is everything the banner shows.
type Info struct {
	Name     string
	Rarity   int // 0 common ... 5 collector
	Grimm    bool
	Level    int64
	XP       int64
	XPToNext int64
	Art      image.Image // the card's battle art; nil draws a placeholder
	Stats    []Tile      // one row of up to four
	General  []Tile      // a second row of up to three
	Credits  []string
}

var rarityNames = [...]string{"Common", "Uncommon", "Rare", "Very Rare", "Legendary", "Collector"}

func rarityName(r int) string {
	if r < 0 || r >= len(rarityNames) {
		return ""
	}
	return rarityNames[r]
}

// ArtOf decodes a card's battle art, nil when it cannot be had: the banner
// then draws the placeholder frame.
func ArtOf(cardType string) image.Image {
	r, err := cards.GetEmbeddableImage(cardType, "battle", "png")
	if err != nil {
		return nil
	}
	img, err := png.Decode(r)
	if err != nil {
		return nil
	}
	return img
}

// Number writes n with thin groups of three digits: 12 500.
func Number(n int64) string { return banner.Number(n) }

// Render draws the banner as a PNG.
func Render(w io.Writer, i Info) error {
	img, err := Draw(i)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// Draw draws the banner.
func Draw(i Info) (*image.RGBA, error) {
	f, err := banner.Load()
	if err != nil {
		return nil, err
	}

	img := image.NewRGBA(image.Rect(0, 0, Width, Height))

	// Backdrop: the canvas tones, darker toward the bottom, in a rounded
	// frame.
	banner.VerticalGradient(img, img.Bounds(), banner.Canvas2, banner.Canvas0)
	banner.StrokeRoundRect(img, image.Rect(0, 0, Width, Height), 24, 2, banner.Canvas4)
	banner.ClipCorners(img, 24)

	accent := banner.RarityColor(i.Rarity)

	drawArt(img, f, i)

	// Header: the card's name, its level and rarity, its XP.
	const left = 436
	name := banner.Fit(f.Name, banner.Printable(f.NameFont, i.Name), Width-40-left)
	banner.Text(img, f.Name, name, left, 82, banner.InkHi)

	line := "LEVEL " + banner.Number(i.Level)
	if r := rarityName(i.Rarity); r != "" {
		line += " · " + strings.ToUpper(r)
	}
	banner.Text(img, f.Level, line, left, 112, accent)

	// XP bar.
	bar := image.Rect(left, 142, Width-40, 156)
	banner.FillRoundRect(img, bar, 7, banner.Canvas3)
	if i.XPToNext > 0 {
		filled := bar
		filled.Max.X = bar.Min.X + int(float64(bar.Dx())*banner.Clamp01(float64(i.XP)/float64(i.XPToNext)))
		if filled.Dx() >= 14 {
			banner.FillRoundRect(img, filled, 7, accent)
		}
	}
	xp := banner.Number(i.XP) + " / " + banner.Number(i.XPToNext) + " XP"
	banner.Text(img, f.Mono, xp, Width-40-banner.Measure(f.Mono, xp), 182, banner.InkLo)

	drawTiles(img, f, i.Stats, left, 200)
	drawTiles(img, f, i.General, left, 292)
	drawStrip(img, f, i.Credits, i.Grimm)

	return img, nil
}

// drawArt draws the card's battle art in a frame of its rarity, or a
// placeholder when there is none.
func drawArt(img *image.RGBA, f banner.Faces, i Info) {
	frame := image.Rect(32, 32, 400, 440)
	banner.FillRoundRect(img, frame, 16, banner.Canvas1)
	if i.Art != nil {
		inner := frame.Inset(6)
		banner.VerticalGradient(img, inner, banner.Mix(banner.Canvas3, banner.RarityColor(i.Rarity), 0.18), banner.Canvas1)
		scaled := image.NewRGBA(inner)
		banner.Scale(scaled, i.Art)
		draw.DrawMask(img, inner, scaled, inner.Min, banner.RoundMask(inner, 12), inner.Min, draw.Over)
	}
	banner.StrokeRoundRect(img, frame, 16, 4, banner.RarityColor(i.Rarity))
	if i.Art == nil {
		msg := "No art"
		banner.Text(img, f.Caption, msg, frame.Min.X+(frame.Dx()-banner.Measure(f.Caption, msg))/2, frame.Min.Y+frame.Dy()/2+8, banner.InkFaint)
	}
}

// drawTiles draws one row of tiles, spread over the column's full width.
func drawTiles(img *image.RGBA, f banner.Faces, row []Tile, left, y int) {
	const right, tileH, gap = Width - 40, 80, 12
	if len(row) == 0 {
		return
	}
	tileW := (right - left - (len(row)-1)*gap) / len(row)
	for k, t := range row {
		if k >= 4 {
			break
		}
		x := left + k*(tileW+gap)
		r := image.Rect(x, y, x+tileW, y+tileH)
		banner.FillRoundRect(img, r, 12, banner.Canvas1)
		banner.StrokeRoundRect(img, r, 12, 1, banner.Canvas3)
		banner.Text(img, f.Label, strings.ToUpper(t.Label), x+16, y+28, banner.InkLo)
		face := f.Value
		if t.Small {
			face = f.Caption
		}
		banner.Text(img, face, banner.Fit(face, banner.Printable(f.NameFont, t.Value), tileW-32), x+16, y+64, banner.InkHi)
	}
}

// drawStrip draws the credits as chips on the left of the strip and the
// Grimm mark on the right. Credits that do not fit fold into "+N".
func drawStrip(img *image.RGBA, f banner.Faces, credits []string, grimm bool) {
	strip := image.Rect(436, 396, Width-32, 452)
	banner.FillRoundRect(img, strip, 14, banner.Canvas1)
	banner.StrokeRoundRect(img, strip, 14, 1, banner.Canvas3)

	const chipH, pad, gap = 32, 14, 8
	chipY := strip.Min.Y + (strip.Dy()-chipH)/2
	chip := func(x int, s string, ink, ring color.RGBA) int {
		w := banner.Measure(f.Mono, s) + 2*pad
		r := image.Rect(x, chipY, x+w, chipY+chipH)
		banner.FillRoundRect(img, r, chipH/2, banner.Canvas2)
		banner.StrokeRoundRect(img, r, chipH/2, 1, ring)
		banner.Text(img, f.Mono, s, x+pad, chipY+21, ink)
		return w
	}
	chipW := func(s string) int { return banner.Measure(f.Mono, s) + 2*pad }

	// The Grimm mark, from the right edge.
	right := strip.Max.X - 12
	if grimm {
		right -= chipW("GRIMM")
		chip(right, "GRIMM", banner.Torch, banner.Mix(banner.Canvas3, banner.Torch, 0.5))
		right -= gap
	}

	label := "CREDITS"
	banner.Text(img, f.Label, label, strip.Min.X+20, chipY+21, banner.InkLo)
	x := strip.Min.X + 20 + banner.Measure(f.Label, label) + 16

	if len(credits) == 0 {
		banner.Text(img, f.Mono, "None", x, chipY+21, banner.InkFaint)
		return
	}
	for k, c := range credits {
		c = banner.Printable(f.NameFont, c)
		rest := len(credits) - k - 1
		more := ""
		if rest > 0 {
			more = "+" + banner.Number(int64(rest))
		}
		// Keep room for the "+N" chip unless this is the last credit.
		need := chipW(c)
		if more != "" {
			need += gap + chipW(more)
		}
		if x+need > right {
			chip(x, "+"+banner.Number(int64(len(credits)-k)), banner.InkLo, banner.Canvas4)
			return
		}
		x += chip(x, c, banner.InkHi, banner.Canvas4) + gap
	}
}
