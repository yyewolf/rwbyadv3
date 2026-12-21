package banner

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Portrait stands a card's cutout art in its tier's light, the way the web's
// GameCard cutout does: a radial glow of the tier over the canvas, a thin rim
// of the tier around the figure and rounded corners. Card art is one
// transparent image for every rarity, so Discord images get their backdrop
// here rather than from the file.
func Portrait(art image.Image, tier color.RGBA, size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// The glow: the tier's dim color around the head, fading to the canvas
	// (GameCard: circle at 50% 38%, gone by 78%).
	center := Mix(Canvas2, tier, 0.35)
	cx, cy := 0.5*float64(size), 0.38*float64(size)
	reach := 0.78 * math.Hypot(float64(size)/2, float64(size)*0.62)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			t := Clamp01(math.Hypot(float64(x)-cx, float64(y)-cy) / reach)
			img.SetRGBA(x, y, Mix(center, Canvas0, t))
		}
	}

	if art != nil {
		fig := image.NewRGBA(img.Bounds())
		xdraw.CatmullRom.Scale(fig, ContainRect(art.Bounds(), fig.Bounds()), art, art.Bounds(), draw.Src, nil)
		drawRim(img, fig, Mix(tier, InkHi, 0.3))
		draw.Draw(img, img.Bounds(), fig, image.Point{}, draw.Over)
	}

	StrokeRoundRect(img, img.Bounds(), float32(size)/16, max(1, size/160), Mix(Canvas2, tier, 0.45))
	ClipCorners(img, float32(size)/16)
	return img
}

// drawRim lights the backdrop just outside the figure in c, like the web's
// drop-shadow rim: where the figure's alpha, spread by a pixel, exceeds its
// own alpha. Working from the soft alpha keeps the rim as smooth as the
// cutout's edge, and it fades out with the art at the bottom.
func drawRim(dst *image.RGBA, fig *image.RGBA, c color.RGBA) {
	b := fig.Bounds()
	alpha := func(x, y int) float64 {
		if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y {
			return 0
		}
		return float64(fig.Pix[fig.PixOffset(x, y)+3]) / 255
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var sum float64
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					sum += alpha(x+dx, y+dy)
				}
			}
			if t := Clamp01((sum/9-alpha(x, y))*1.6) * 0.75; t > 0 {
				dst.SetRGBA(x, y, Mix(dst.RGBAAt(x, y), c, t))
			}
		}
	}
}
