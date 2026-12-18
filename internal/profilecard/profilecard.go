// Package profilecard draws the /profile banner: the selected card's art,
// the player's name, level and XP, and their numbers, in the design
// system's colors and faces (design/core).
package profilecard

import (
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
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

//go:embed fonts/*.ttf
var fontFiles embed.FS

type faces struct {
	name, level, value, label, mono, caption font.Face
	nameFont                                 *opentype.Font
}

var (
	loadOnce sync.Once
	loaded   faces
	loadErr  error
)

func load() (faces, error) {
	loadOnce.Do(func() {
		parse := func(name string) *opentype.Font {
			if loadErr != nil {
				return nil
			}
			b, err := fontFiles.ReadFile("fonts/" + name)
			if err != nil {
				loadErr = err
				return nil
			}
			f, err := opentype.Parse(b)
			if err != nil {
				loadErr = err
			}
			return f
		}
		face := func(f *opentype.Font, size float64) font.Face {
			if loadErr != nil {
				return nil
			}
			ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
			if err != nil {
				loadErr = err
			}
			return ff
		}

		display := parse("chakra-petch-700-latin.ttf")
		displaySemi := parse("chakra-petch-600-latin.ttf")
		body := parse("sora-400-latin.ttf")
		mono := parse("jetbrains-mono-500-latin.ttf")

		loaded = faces{
			nameFont: display,
			name:     face(display, 46),
			level:    face(displaySemi, 24),
			value:    face(displaySemi, 30),
			label:    face(body, 14),
			mono:     face(mono, 16),
			caption:  face(displaySemi, 20),
		}
	})
	return loaded, loadErr
}

// Render draws the banner as a PNG.
func Render(w io.Writer, p Profile) error {
	img, err := Draw(p)
	if err != nil {
		return err
	}
	return png.Encode(w, img)
}

// Draw draws the banner.
func Draw(p Profile) (*image.RGBA, error) {
	f, err := load()
	if err != nil {
		return nil, err
	}

	img := image.NewRGBA(image.Rect(0, 0, Width, Height))

	// Backdrop: the canvas tones, darker toward the bottom, in a rounded
	// frame.
	verticalGradient(img, img.Bounds(), canvas2, canvas0)
	strokeRoundRect(img, image.Rect(0, 0, Width, Height), 24, 2, canvas4)
	clipCorners(img, 24)

	accent := torch
	if p.Card != nil {
		accent = rarityColor(p.Card.Rarity)
	}

	drawCard(img, f, p.Card)

	// Header: avatar, name, level.
	const left = 380
	avatarBox := image.Rect(left, 36, left+84, 36+84)
	drawAvatar(img, f, avatarBox, p.Avatar, p.Name, accent)

	name := fit(f.nameFont, f.name, printable(f.nameFont, p.Name), Width-40-(left+104))
	text(img, f.name, name, left+104, 82, inkHi)
	text(img, f.level, "LEVEL "+itoa(p.Level), left+104, 112, torch)

	// XP bar.
	bar := image.Rect(left, 142, Width-40, 156)
	fillRoundRect(img, bar, 7, canvas3)
	if p.XPToNext > 0 {
		filled := bar
		filled.Max.X = bar.Min.X + int(float64(bar.Dx())*clamp01(float64(p.XP)/float64(p.XPToNext)))
		if filled.Dx() >= 14 {
			fillRoundRect(img, filled, 7, torch)
		}
	}
	xp := itoa(p.XP) + " / " + itoa(p.XPToNext) + " XP"
	text(img, f.mono, xp, Width-40-measure(f.mono, xp), 182, inkLo)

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
		fillRoundRect(img, r, 12, canvas1)
		strokeRoundRect(img, r, 12, 1, canvas3)
		text(img, f.label, strings.ToUpper(t.Label), x+16, y+28, inkLo)
		text(img, f.value, fit(nil, f.value, printable(f.nameFont, t.Value), tileW-32), x+16, y+64, inkHi)
	}

	drawStrip(img, f, p.Badges, p.Status)

	return img, nil
}

// drawStrip draws the bottom strip: the badges held as chips on the left,
// the running timers on the right. Badges that do not fit fold into "+N".
func drawStrip(img *image.RGBA, f faces, badges, status []string) {
	strip := image.Rect(32, 396, Width-32, 452)
	fillRoundRect(img, strip, 14, canvas1)
	strokeRoundRect(img, strip, 14, 1, canvas3)

	const chipH, pad, gap = 32, 14, 8
	chipY := strip.Min.Y + (strip.Dy()-chipH)/2
	chip := func(x int, s string, ink, ring color.RGBA) int {
		w := measure(f.mono, s) + 2*pad
		r := image.Rect(x, chipY, x+w, chipY+chipH)
		fillRoundRect(img, r, chipH/2, canvas2)
		strokeRoundRect(img, r, chipH/2, 1, ring)
		text(img, f.mono, s, x+pad, chipY+21, ink)
		return w
	}
	chipW := func(s string) int { return measure(f.mono, s) + 2*pad }

	// Timers, from the right edge.
	right := strip.Max.X - 12
	for i := len(status) - 1; i >= 0; i-- {
		s := printable(f.nameFont, status[i])
		if s == "" {
			continue
		}
		right -= chipW(s)
		chip(right, s, torch, mix(canvas3, torch, 0.5))
		right -= gap
	}

	label := "BADGES"
	text(img, f.label, label, strip.Min.X+20, chipY+21, inkLo)
	x := strip.Min.X + 20 + measure(f.label, label) + 16

	if len(badges) == 0 {
		text(img, f.mono, "None yet", x, chipY+21, inkFaint)
		return
	}
	for i, b := range badges {
		b = printable(f.nameFont, b)
		rest := len(badges) - i - 1
		more := ""
		if rest > 0 {
			more = "+" + itoa(int64(rest))
		}
		// Keep room for the "+N" chip unless this is the last badge.
		need := chipW(b)
		if more != "" {
			need += gap + chipW(more)
		}
		if x+need > right {
			chip(x, "+"+itoa(int64(len(badges)-i)), inkLo, canvas4)
			return
		}
		x += chip(x, b, inkHi, canvas4) + gap
	}
}

// drawCard draws the selected card's art in a frame of its rarity, its
// title below, or a placeholder when no card is selected.
func drawCard(img *image.RGBA, f faces, c *Card) {
	frame := image.Rect(32, 32, 340, 316)

	if c == nil {
		fillRoundRect(img, frame, 16, canvas1)
		strokeRoundRect(img, frame, 16, 2, canvas4)
		msg := "No card selected"
		text(img, f.caption, msg, frame.Min.X+(frame.Dx()-measure(f.caption, msg))/2, frame.Min.Y+frame.Dy()/2+8, inkFaint)
		return
	}

	col := rarityColor(c.Rarity)

	fillRoundRect(img, frame, 16, canvas1)
	if c.Art != nil {
		inner := frame.Inset(6)
		verticalGradient(img, inner, mix(canvas3, col, 0.18), canvas1)
		scaled := image.NewRGBA(inner)
		xdraw.CatmullRom.Scale(scaled, containRect(c.Art.Bounds(), inner), c.Art, c.Art.Bounds(), draw.Src, nil)
		draw.DrawMask(img, inner, scaled, inner.Min, roundMask(inner, 12), inner.Min, draw.Over)
	}
	strokeRoundRect(img, frame, 16, 4, col)

	title := fit(f.nameFont, f.caption, printable(f.nameFont, c.Title), frame.Dx())
	text(img, f.caption, title, frame.Min.X+(frame.Dx()-measure(f.caption, title))/2, frame.Max.Y+36, col)
}

// drawAvatar draws the player's avatar in a circle ringed with accent, or
// their initial when there is no avatar.
func drawAvatar(img *image.RGBA, f faces, box image.Rectangle, avatar image.Image, name string, accent color.RGBA) {
	fillCircle(img, box.Inset(-3), accent)
	if avatar == nil {
		fillCircle(img, box, canvas3)
		initial := strings.ToUpper(firstRune(printable(f.nameFont, name)))
		text(img, f.name, initial, box.Min.X+(box.Dx()-measure(f.name, initial))/2, box.Min.Y+box.Dy()/2+16, inkHi)
		return
	}

	scaled := image.NewRGBA(box)
	xdraw.CatmullRom.Scale(scaled, box, avatar, avatar.Bounds(), draw.Src, nil)
	draw.DrawMask(img, box, scaled, box.Min, circleMask(box), box.Min, draw.Over)
}

// text draws s with its baseline at (x, y).
// The faces have no glyph for Ⱡ, the liens sign: text and measure draw it
// as the face's L crossed by two bars.
const lien = 'Ⱡ'

func text(img draw.Image, face font.Face, s string, x, y int, c color.Color) {
	src := image.NewUniform(c)
	d := font.Drawer{Dst: img, Src: src, Face: face, Dot: fixed.P(x, y)}
	for i, part := range strings.Split(s, string(lien)) {
		if i > 0 {
			drawLien(&d)
		}
		d.DrawString(part)
	}
}

// drawLien draws Ⱡ at d's dot and advances it.
func drawLien(d *font.Drawer) {
	bounds, adv := font.BoundString(d.Face, "L")
	x0 := d.Dot.X
	d.DrawString("L")

	m := d.Face.Metrics()
	capH := m.CapHeight.Ceil()
	if capH <= 0 {
		capH = (bounds.Max.Y - bounds.Min.Y).Ceil()
	}
	thick := max(2, capH/9)
	left := (x0 + bounds.Min.X).Floor() - thick
	right := (x0 + bounds.Min.X).Floor() + adv.Ceil()*11/20
	base := d.Dot.Y.Round()
	for _, at := range []int{capH * 9 / 20, capH * 13 / 20} {
		top := base - at - thick/2
		draw.Draw(d.Dst, image.Rect(left, top, right, top+thick), d.Src, image.Point{}, draw.Over)
	}
}

func measure(face font.Face, s string) int {
	return font.MeasureString(face, strings.ReplaceAll(s, string(lien), "L")).Ceil()
}

// fit shortens s with an ellipsis until it is at most width wide.
func fit(_ *opentype.Font, face font.Face, s string, width int) string {
	if measure(face, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && measure(face, string(r)+"…") > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// printable keeps the runes the face can draw: the embedded faces cover
// Latin only, and a missing glyph would draw as a box.
func printable(f *opentype.Font, s string) string {
	var buf sfnt.Buffer
	var b strings.Builder
	for _, r := range s {
		if i, err := f.GlyphIndex(&buf, r); r == lien || err == nil && i != 0 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return "?"
}

func clamp01(v float64) float64 {
	return max(0, min(1, v))
}

// containRect is the largest rectangle of src's aspect ratio inside dst,
// centered across and resting on dst's bottom: the art stands on the frame.
func containRect(src, dst image.Rectangle) image.Rectangle {
	scale := min(float64(dst.Dx())/float64(src.Dx()), float64(dst.Dy())/float64(src.Dy()))
	w, h := int(float64(src.Dx())*scale), int(float64(src.Dy())*scale)
	x := dst.Min.X + (dst.Dx()-w)/2
	return image.Rect(x, dst.Max.Y-h, x+w, dst.Max.Y)
}

// Number writes n with thin groups of three digits: 12 500.
func Number(n int64) string { return itoa(n) }

// compactSuffixes names each thousand group, 10^3 K through 10^18 Qi, the
// full int64 range.
var compactSuffixes = []string{"", "K", "M", "B", "T", "Qa", "Qi"}

// Compact minifies big amounts to three significant figures, like the web's
// formatLienCompact: below 10,000 it is Number, from 10,000 up it is
// 10.0K, 12.4K, 1.00M and so on, so a tile never truncates a wallet.
func Compact(n int64) string {
	abs := n
	neg := abs < 0
	if neg {
		abs = -abs
	}
	if abs < 10_000 {
		return Number(n)
	}

	// Round to three significant figures before choosing the suffix, so
	// 999 999 reads 1.00M, not 1 000K.
	group0 := 0
	for r := abs; r >= 1_000; r /= 10 {
		group0++
	}
	scale := pow10(group0)
	rounded := (abs + scale/2) / scale * scale

	digits := 1
	for r := rounded; r >= 10; r /= 10 {
		digits++
	}
	group := (digits - 1) / 3
	scale = pow10(group * 3)

	// The mantissa scaled by 1000: two whole digits keep one decimal,
	// one keeps two, three keep none.
	v1000 := rounded / (scale / 1000)
	ipart := v1000 / 1000
	fpart := v1000 % 1000
	idigits := 1
	for r := ipart; r >= 10; r /= 10 {
		idigits++
	}

	s := itoa(ipart)
	if frac := 3 - idigits; frac > 0 {
		pad := []byte{byte('0' + fpart/100%10), byte('0' + fpart/10%10), byte('0' + fpart%10)}
		s += "." + string(pad[:frac])
	}
	if neg {
		s = "-" + s
	}
	return s + compactSuffixes[group]
}

func pow10(n int) int64 {
	p := int64(1)
	for i := 0; i < n; i++ {
		p *= 10
	}
	return p
}

func itoa(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for i := 0; ; i++ {
		if i > 0 && i%3 == 0 {
			digits = append(digits, ' ')
		}
		digits = append(digits, byte('0'+n%10))
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		digits = append(digits, '-')
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}
