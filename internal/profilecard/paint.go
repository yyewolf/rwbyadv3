package profilecard

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

// The design system's tokens (design/core/css/tokens.css).
var (
	canvas0  = hex(0x120A1C)
	canvas1  = hex(0x1B1029)
	canvas2  = hex(0x241539)
	canvas3  = hex(0x2E1C49)
	canvas4  = hex(0x392258)
	inkHi    = hex(0xF2ECFA)
	inkLo    = hex(0x9C8FB5)
	inkFaint = hex(0x6E6288)
	torch    = hex(0xF2A93B)

	rarities = []color.RGBA{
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

func rarityColor(r int) color.RGBA {
	if r < 0 || r >= len(rarities) {
		return rarities[0]
	}
	return rarities[r]
}

// mix blends a toward b: t=0 is a, t=1 is b.
func mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: 0xFF}
}

func verticalGradient(img *image.RGBA, r image.Rectangle, top, bottom color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		c := mix(top, bottom, float64(y-r.Min.Y)/float64(max(1, r.Dy()-1)))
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

// roundMask is an anti-aliased mask of a rounded rectangle filling r, in
// image coordinates.
func roundMask(r image.Rectangle, rad float32) *image.Alpha {
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	roundRectPath(z, 0, 0, float32(r.Dx()), float32(r.Dy()), rad)
	mask := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	mask.Rect = r // same pixels, placed at r
	return mask
}

func fillRoundRect(img *image.RGBA, r image.Rectangle, rad float32, c color.RGBA) {
	draw.DrawMask(img, r, image.NewUniform(c), image.Point{}, roundMask(r, rad), r.Min, draw.Over)
}

// strokeRoundRect draws a rounded outline of the given width inside r.
func strokeRoundRect(img *image.RGBA, r image.Rectangle, rad float32, width int, c color.RGBA) {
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

// clipCorners makes the image's corners transparent, rounded by rad.
func clipCorners(img *image.RGBA, rad float32) {
	mask := roundMask(img.Bounds(), rad)
	for i := range mask.Pix {
		a := uint32(mask.Pix[i])
		for c := range 4 {
			img.Pix[i*4+c] = uint8(uint32(img.Pix[i*4+c]) * a / 0xFF)
		}
	}
}

func circleMask(r image.Rectangle) *image.Alpha {
	return roundMask(r, float32(min(r.Dx(), r.Dy()))/2)
}

func fillCircle(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.DrawMask(img, r, image.NewUniform(c), image.Point{}, circleMask(r), r.Min, draw.Over)
}
