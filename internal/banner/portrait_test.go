package banner

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// figure is a stand-in cutout: an opaque block on transparency.
func figure() image.Image {
	art := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := 128; y < 512; y++ {
		for x := 160; x < 352; x++ {
			art.SetRGBA(x, y, color.RGBA{R: 200, G: 30, B: 40, A: 255})
		}
	}
	return art
}

func TestPortraitStandsTheArtInTierLight(t *testing.T) {
	tier := RarityColor(4)
	img := Portrait(figure(), tier, 256)

	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("size %v", img.Bounds())
	}
	if a := img.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("corner alpha %d, want rounded off", a)
	}
	// The figure sits in the middle, scaled from 512 to 256.
	if c := img.RGBAAt(128, 200); c.R != 200 || c.G != 30 {
		t.Errorf("figure pixel %v", c)
	}
	// The glow beside the head leans toward the tier (gold: red over blue).
	glow := img.RGBAAt(40, 97)
	if glow.R <= glow.B {
		t.Errorf("glow %v carries no gold", glow)
	}
	// The rim rings the figure's edge in the tier's light.
	rim, beside := img.RGBAAt(79, 200), img.RGBAAt(70, 200)
	if rim.G <= beside.G {
		t.Errorf("rim %v not lighter than backdrop %v", rim, beside)
	}
}

func TestPortraitWithoutArtIsTheBackdrop(t *testing.T) {
	img := Portrait(nil, RarityColor(0), 64)
	if img.RGBAAt(32, 24).A != 255 {
		t.Error("backdrop not opaque")
	}
}

// TestWritePortraitSamples writes a portrait per tier of the repo's Ruby art
// when PORTRAIT_OUT names a directory, for looking at.
func TestWritePortraitSamples(t *testing.T) {
	dir := os.Getenv("PORTRAIT_OUT")
	if dir == "" {
		t.Skip("PORTRAIT_OUT not set")
	}
	for _, id := range []string{"ruby", "nevermore", "ciel-soleil/easter"} {
		f, err := os.Open(filepath.Join("..", "..", "cards", "img", id, "battle.png"))
		if err != nil {
			t.Fatal(err)
		}
		art, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		for r := range Rarities {
			out, err := os.Create(filepath.Join(dir, filepath.Base(id)+"-"+string(rune('0'+r))+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(out, Portrait(art, RarityColor(r), 320)); err != nil {
				t.Fatal(err)
			}
			out.Close()
		}
	}
}
