package infocard

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func sample(art image.Image) Info {
	return Info{
		Name:     "Ruby Rose",
		Rarity:   4,
		Level:    30,
		XP:       1_340,
		XPToNext: 2_100,
		Art:      art,
		Stats: []Tile{
			{Label: "Health", Value: "3 442"},
			{Label: "Aura", Value: "1 720"},
			{Label: "Armor", Value: "154"},
			{Label: "Damage", Value: "899"},
		},
		General: []Tile{
			{Label: "Value", Value: "87.50%"},
			{Label: "Category", Value: "Team RWBY, Summer", Small: true},
			{Label: "Dust buffs", Value: "+2"},
		},
		Credits: []string{"Art by @someone", "Card by @other"},
	}
}

func TestDrawSizes(t *testing.T) {
	art := image.NewRGBA(image.Rect(0, 0, 460, 400))
	for _, info := range []Info{sample(art), sample(nil)} {
		img, err := Draw(info)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != Width || img.Bounds().Dy() != Height {
			t.Fatalf("banner is %v", img.Bounds())
		}
		// Corners are clipped to transparent.
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("corner is not transparent")
		}
	}
}

// INFOCARD_OUT=dir writes sample banners there, to look at them.
func TestWriteSamples(t *testing.T) {
	dir := os.Getenv("INFOCARD_OUT")
	if dir == "" {
		t.Skip("INFOCARD_OUT is not set")
	}
	art, err := os.Open("../../cards/img/ruby/battle.png")
	if err != nil {
		t.Fatal(err)
	}
	defer art.Close()
	decoded, err := png.Decode(art)
	if err != nil {
		t.Fatal(err)
	}
	grimm := sample(decoded)
	grimm.Name, grimm.Rarity, grimm.Grimm, grimm.Credits, grimm.General = "Beowolf", 2, true, nil, grimm.General[:1]
	for name, info := range map[string]Info{
		"card":   sample(decoded),
		"no-art": sample(nil),
		"grimm":  grimm,
	} {
		var buf bytes.Buffer
		if err := Render(&buf, info); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
