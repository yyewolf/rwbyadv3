package banner

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

// The design system's tokens (design/core/css/tokens.css).
var (
	Canvas0  = hex(0x120A1C)
	Canvas1  = hex(0x1B1029)
	Canvas2  = hex(0x241539)
	Canvas3  = hex(0x2E1C49)
	Canvas4  = hex(0x392258)
	InkHi    = hex(0xF2ECFA)
	InkLo    = hex(0x9C8FB5)
	InkFaint = hex(0x6E6288)
	Torch    = hex(0xF2A93B)

	Rarities = []color.RGBA{
		hex(0x808080), // common
		hex(0x7CFC00), // uncommon
		hex(0x87CEEB), // rare
		hex(0xBA55D3), // very rare
		hex(0xFFD700), // legendary
		hex(0xFF0000), // collector
	}
)

func hex(v uint32) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xFF}
}

func RarityColor(r int) color.RGBA {
	if r < 0 || r >= len(Rarities) {
		return Rarities[0]
	}
	return Rarities[r]
}

// Mix blends a toward b: t=0 is a, t=1 is b.
func Mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: 0xFF}
}

func VerticalGradient(img *image.RGBA, r image.Rectangle, top, bottom color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		c := Mix(top, bottom, float64(y-r.Min.Y)/float64(max(1, r.Dy()-1)))
		draw.Draw(img, image.Rect(r.Min.X, y, r.Max.X, y+1), image.NewUniform(c), image.Point{}, draw.Src)
	}
}

// roundRectPath adds a rounded rectangle to z, in z's coordinates.
func roundRectPath(z *vector.Rasterizer, x0, y0, x1, y1, rad float32) {
	const k = 0.5523 // cubic approximation of a quarter circle
	z.MoveTo(x0+rad, y0)
	z.LineTo(x1-rad, y0)
	z.CubeTo(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
	z.LineTo(x1, y1-rad)
	z.CubeTo(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
	z.LineTo(x0+rad, y1)
	z.CubeTo(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
	z.LineTo(x0, y0+rad)
	z.CubeTo(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
	z.ClosePath()
}

// RoundMask is an anti-aliased mask of a rounded rectangle filling r, in
// image coordinates.
func RoundMask(r image.Rectangle, rad float32) *image.Alpha {
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	roundRectPath(z, 0, 0, float32(r.Dx()), float32(r.Dy()), rad)
	mask := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	mask.Rect = r // same pixels, placed at r
	return mask
}

func FillRoundRect(img *image.RGBA, r image.Rectangle, rad float32, c color.RGBA) {
	draw.DrawMask(img, r, image.NewUniform(c), image.Point{}, RoundMask(r, rad), r.Min, draw.Over)
}

// StrokeRoundRect draws a rounded outline of the given width inside r.
func StrokeRoundRect(img *image.RGBA, r image.Rectangle, rad float32, width int, c color.RGBA) {
	w := float32(width)
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	z.DrawOp = draw.Over
	roundRectPath(z, 0, 0, float32(r.Dx()), float32(r.Dy()), rad)
	// The inner path runs the other way: the non-zero fill leaves a ring.
	x0, y0, x1, y1, ir := w, w, float32(r.Dx())-w, float32(r.Dy())-w, max(rad-w, 0)
	const k = 0.5523
	z.MoveTo(x0+ir, y0)
	z.CubeTo(x0+ir-ir*k, y0, x0, y0+ir-ir*k, x0, y0+ir)
	z.LineTo(x0, y1-ir)
	z.CubeTo(x0, y1-ir+ir*k, x0+ir-ir*k, y1, x0+ir, y1)
	z.LineTo(x1-ir, y1)
	z.CubeTo(x1-ir+ir*k, y1, x1, y1-ir+ir*k, x1, y1-ir)
	z.LineTo(x1, y0+ir)
	z.CubeTo(x1, y0+ir-ir*k, x1-ir+ir*k, y0, x1-ir, y0)
	z.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	mask.Rect = r
	draw.DrawMask(img, r, image.NewUniform(c), image.Point{}, mask, r.Min, draw.Over)
}

// ClipCorners makes the image's corners transparent, rounded by rad.
func ClipCorners(img *image.RGBA, rad float32) {
	mask := RoundMask(img.Bounds(), rad)
	for i := range mask.Pix {
		a := uint32(mask.Pix[i])
		for c := range 4 {
			img.Pix[i*4+c] = uint8(uint32(img.Pix[i*4+c]) * a / 0xFF)
		}
	}
}

func CircleMask(r image.Rectangle) *image.Alpha {
	return RoundMask(r, float32(min(r.Dx(), r.Dy()))/2)
}

func FillCircle(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.DrawMask(img, r, image.NewUniform(c), image.Point{}, CircleMask(r), r.Min, draw.Over)
}
