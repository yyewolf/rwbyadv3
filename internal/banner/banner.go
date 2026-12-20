// Package banner is the shared foundation of the bot's drawn banners: the
// embedded faces, the text helpers and the number formats. The design
// system's colors and the paint primitives live in paint.go; the layout of
// each banner lives in its own package (profilecard, infocard) on top.
package banner

import (
	"embed"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Faces are the banner faces, parsed once. NameFont is the display face
// itself, for checking which runes it can draw.
type Faces struct {
	Name, Level, Value, Label, Mono, Caption font.Face
	NameFont                                 *opentype.Font
}

//go:embed fonts/*.ttf
var fontFiles embed.FS

var (
	loadOnce sync.Once
	loaded   Faces
	loadErr  error
)

// Load parses the embedded faces once and returns them.
func Load() (Faces, error) {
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

		loaded = Faces{
			NameFont: display,
			Name:     face(display, 46),
			Level:    face(displaySemi, 24),
			Value:    face(displaySemi, 30),
			Label:    face(body, 14),
			Mono:     face(mono, 16),
			Caption:  face(displaySemi, 20),
		}
	})
	return loaded, loadErr
}

// Text draws s with its baseline at (x, y).
// The faces have no glyph for Ⱡ, the liens sign: Text and Measure draw it
// as the face's L crossed by two bars.
const Lien = 'Ⱡ'

func Text(img draw.Image, face font.Face, s string, x, y int, c color.Color) {
	src := image.NewUniform(c)
	d := font.Drawer{Dst: img, Src: src, Face: face, Dot: fixed.P(x, y)}
	for i, part := range strings.Split(s, string(Lien)) {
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

func Measure(face font.Face, s string) int {
	return font.MeasureString(face, strings.ReplaceAll(s, string(Lien), "L")).Ceil()
}

// Fit shortens s with an ellipsis until it is at most width wide.
func Fit(face font.Face, s string, width int) string {
	if Measure(face, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && Measure(face, string(r)+"…") > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// Printable keeps the runes the face can draw: the embedded faces cover
// Latin only, and a missing glyph would draw as a box.
func Printable(f *opentype.Font, s string) string {
	var buf sfnt.Buffer
	var b strings.Builder
	for _, r := range s {
		if i, err := f.GlyphIndex(&buf, r); r == Lien || err == nil && i != 0 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// ContainRect is the largest rectangle of src's aspect ratio inside dst,
// centered across and resting on dst's bottom: the art stands on the frame.
func ContainRect(src, dst image.Rectangle) image.Rectangle {
	scale := min(float64(dst.Dx())/float64(src.Dx()), float64(dst.Dy())/float64(src.Dy()))
	w, h := int(float64(src.Dx())*scale), int(float64(src.Dy())*scale)
	x := dst.Min.X + (dst.Dx()-w)/2
	return image.Rect(x, dst.Max.Y-h, x+w, dst.Max.Y)
}

// Scale draws src into dst contained by ContainRect: the art stands on the
// bottom of the box, centered across.
func Scale(dst *image.RGBA, src image.Image) {
	xdraw.CatmullRom.Scale(dst, ContainRect(src.Bounds(), dst.Bounds()), src, src.Bounds(), draw.Src, nil)
}

func FirstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return "?"
}

func Clamp01(v float64) float64 {
	return max(0, min(1, v))
}
