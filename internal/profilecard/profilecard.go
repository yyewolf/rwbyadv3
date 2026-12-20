// Package profilecard draws the /profile banner: the selected card's art,
// the player's name, level and XP, and their numbers, in the design
// system's colors and faces (design/core). The paint and faces live in
// internal/banner.
package profilecard

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/banner"
	xdraw "golang.org/x/image/draw"
)

// Size of the banner. It is sent alone, without an embed: Discord scales
// it to the chat's width, and 1000x480 stays sharp at that size.
const (
	Width  = 1000
	Height = 480
)

// Tile is one number of the banner: a label above a value.
type Tile struct {
	Label string
	Value string
}

// Card is the selected card, as the banner shows it.
type Card struct {
	Art    image.Image // the card's battle art; nil draws a placeholder
	Title  string      // e.g. "Lv 12 Ruby Rose"
	Rarity int         // 0 common … 5 collector
}

// Profile is everything the banner shows.
type Profile struct {
	Name     string
	Avatar   image.Image // nil draws the name's initial
	Level    int64
	XP       int64
	XPToNext int64
	Card     *Card // nil when no card is selected
	Tiles    []Tile
	Badges   []string // names of the badges held, in registry order
	Status   []string // running timers, e.g. "XP boost 42m left"
}

// Render draws the banner as a PNG.
func Render(w io.Writer, p Profile) error {
	img, err := Draw(p)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// Number writes n with thin groups of three digits: 12 500.
func Number(n int64) string { return banner.Number(n) }

// Compact minifies big amounts to three significant figures: 10.0K, 1.23B.
func Compact(n int64) string { return banner.Compact(n) }

// Draw draws the banner.
func Draw(p Profile) (*image.RGBA, error) {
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

	accent := banner.Torch
	if p.Card != nil {
		accent = banner.RarityColor(p.Card.Rarity)
	}

	drawCard(img, f, p.Card)

	// Header: avatar, name, level.
	const left = 380
	avatarBox := image.Rect(left, 36, left+84, 36+84)
	drawAvatar(img, f, avatarBox, p.Avatar, p.Name, accent)

	name := banner.Fit(f.Name, banner.Printable(f.NameFont, p.Name), Width-40-(left+104))
	banner.Text(img, f.Name, name, left+104, 82, banner.InkHi)
	banner.Text(img, f.Level, "LEVEL "+banner.Number(p.Level), left+104, 112, banner.Torch)

	// XP bar.
	bar := image.Rect(left, 142, Width-40, 156)
	banner.FillRoundRect(img, bar, 7, banner.Canvas3)
	if p.XPToNext > 0 {
		filled := bar
		filled.Max.X = bar.Min.X + int(float64(bar.Dx())*banner.Clamp01(float64(p.XP)/float64(p.XPToNext)))
		if filled.Dx() >= 14 {
			banner.FillRoundRect(img, filled, 7, banner.Torch)
		}
	}
	xp := banner.Number(p.XP) + " / " + banner.Number(p.XPToNext) + " XP"
	banner.Text(img, f.Mono, xp, Width-40-banner.Measure(f.Mono, xp), 182, banner.InkLo)

	// Tiles: up to two rows of three.
	const cols = 3
	tileW, tileH, gap := (Width-40-left-2*12)/cols, 80, 12
	for i, t := range p.Tiles {
		if i >= 2*cols {
			break
		}
		x := left + (i%cols)*(tileW+gap)
		y := 200 + (i/cols)*(tileH+gap)
		r := image.Rect(x, y, x+tileW, y+tileH)
		banner.FillRoundRect(img, r, 12, banner.Canvas1)
		banner.StrokeRoundRect(img, r, 12, 1, banner.Canvas3)
		banner.Text(img, f.Label, strings.ToUpper(t.Label), x+16, y+28, banner.InkLo)
		banner.Text(img, f.Value, banner.Fit(f.Value, banner.Printable(f.NameFont, t.Value), tileW-32), x+16, y+64, banner.InkHi)
	}

	drawStrip(img, f, p.Badges, p.Status)

	return img, nil
}

// drawStrip draws the bottom strip: the badges held as chips on the left,
// the running timers on the right. Badges that do not fit fold into "+N".
func drawStrip(img *image.RGBA, f banner.Faces, badges, status []string) {
	strip := image.Rect(32, 396, Width-32, 452)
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

	// Timers, from the right edge.
	right := strip.Max.X - 12
	for i := len(status) - 1; i >= 0; i-- {
		s := banner.Printable(f.NameFont, status[i])
		if s == "" {
			continue
		}
		right -= chipW(s)
		chip(right, s, banner.Torch, banner.Mix(banner.Canvas3, banner.Torch, 0.5))
		right -= gap
	}

	label := "BADGES"
	banner.Text(img, f.Label, label, strip.Min.X+20, chipY+21, banner.InkLo)
	x := strip.Min.X + 20 + banner.Measure(f.Label, label) + 16

	if len(badges) == 0 {
		banner.Text(img, f.Mono, "None yet", x, chipY+21, banner.InkFaint)
		return
	}
	for i, b := range badges {
		b = banner.Printable(f.NameFont, b)
		rest := len(badges) - i - 1
		more := ""
		if rest > 0 {
			more = "+" + banner.Number(int64(rest))
		}
		// Keep room for the "+N" chip unless this is the last badge.
		need := chipW(b)
		if more != "" {
			need += gap + chipW(more)
		}
		if x+need > right {
			chip(x, "+"+banner.Number(int64(len(badges)-i)), banner.InkLo, banner.Canvas4)
			return
		}
		x += chip(x, b, banner.InkHi, banner.Canvas4) + gap
	}
}

// drawCard draws the selected card's art in a frame of its rarity, its
// title below, or a placeholder when no card is selected.
func drawCard(img *image.RGBA, f banner.Faces, c *Card) {
	frame := image.Rect(32, 32, 340, 316)

	if c == nil {
		banner.FillRoundRect(img, frame, 16, banner.Canvas1)
		banner.StrokeRoundRect(img, frame, 16, 2, banner.Canvas4)
		msg := "No card selected"
		banner.Text(img, f.Caption, msg, frame.Min.X+(frame.Dx()-banner.Measure(f.Caption, msg))/2, frame.Min.Y+frame.Dy()/2+8, banner.InkFaint)
		return
	}

	col := banner.RarityColor(c.Rarity)

	banner.FillRoundRect(img, frame, 16, banner.Canvas1)
	if c.Art != nil {
		inner := frame.Inset(6)
		banner.VerticalGradient(img, inner, banner.Mix(banner.Canvas3, col, 0.18), banner.Canvas1)
		scaled := image.NewRGBA(inner)
		banner.Scale(scaled, c.Art)
		draw.DrawMask(img, inner, scaled, inner.Min, banner.RoundMask(inner, 12), inner.Min, draw.Over)
	}
	banner.StrokeRoundRect(img, frame, 16, 4, col)

	title := banner.Fit(f.Caption, banner.Printable(f.NameFont, c.Title), frame.Dx())
	banner.Text(img, f.Caption, title, frame.Min.X+(frame.Dx()-banner.Measure(f.Caption, title))/2, frame.Max.Y+36, col)
}

// drawAvatar draws the player's avatar in a circle ringed with accent, or
// their initial when there is no avatar.
func drawAvatar(img *image.RGBA, f banner.Faces, box image.Rectangle, avatar image.Image, name string, accent color.RGBA) {
	banner.FillCircle(img, box.Inset(-3), accent)
	if avatar == nil {
		banner.FillCircle(img, box, banner.Canvas3)
		initial := strings.ToUpper(banner.FirstRune(banner.Printable(f.NameFont, name)))
		banner.Text(img, f.Name, initial, box.Min.X+(box.Dx()-banner.Measure(f.Name, initial))/2, box.Min.Y+box.Dy()/2+16, banner.InkHi)
		return
	}

	scaled := image.NewRGBA(box)
	xdraw.CatmullRom.Scale(scaled, box, avatar, avatar.Bounds(), draw.Src, nil)
	draw.DrawMask(img, box, scaled, box.Min, banner.CircleMask(box), box.Min, draw.Over)
}
