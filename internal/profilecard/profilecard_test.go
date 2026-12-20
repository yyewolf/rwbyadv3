package profilecard

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/banner"
)

func sample(card *Card) Profile {
	return Profile{
		Name:     "Weiss Schnee ❄️ 雪",
		Level:    27,
		XP:       1340,
		XPToNext: 2100,
		Card:     card,
		Tiles: []Tile{
			{"Liens", Number(125400) + " Ⱡ"},
			{"Dust", "14"},
			{"Locked", Number(3000) + " Ⱡ"},
			{"Cards", "48 / 60"},
			{"Boxes", "3 / 5"},
			{"Dungeons", "2 left"},
		},
		Badges: []string{"Veteran", "Developer", "RWBY Fan", "JNPR Fan", "STRQ Fan", "CFVY Fan", "FNKI Fan"},
		Status: []string{"Dungeons back in 3h 20m", "XP boost 42m left"},
	}
}

func TestDrawSizes(t *testing.T) {
	art := image.NewRGBA(image.Rect(0, 0, 460, 400))
	for _, card := range []*Card{nil, {Art: art, Title: "Lv 30 Ruby Rose", Rarity: 4}, {Title: "no art", Rarity: 9}} {
		img, err := Draw(sample(card))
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

func TestPrintableDropsMissingGlyphs(t *testing.T) {
	f, err := banner.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := banner.Printable(f.NameFont, "Weiss ❄️ 雪"); got != "Weiss" {
		t.Errorf("printable = %q", got)
	}
	if got := banner.Printable(f.NameFont, "雪"); got != "" {
		t.Errorf("printable = %q", got)
	}
}

func TestNumber(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1 000", 125400: "125 400", -4500: "-4 500"} {
		if got := Number(n); got != want {
			t.Errorf("Number(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestCompact pins the banner's minified amounts: below 10,000 they are
// Number, from 10,000 up three significant figures with a suffix, matching
// the web's formatLienCompact.
func TestCompact(t *testing.T) {
	for n, want := range map[int64]string{
		0:                 "0",
		999:               "999",
		1234:              "1 234",
		9999:              "9 999",
		10_000:            "10.0K",
		10_400:            "10.4K",
		123_456:           "123K",
		999_000:           "999K",
		999_999:           "1.00M",
		2_345_678:         "2.35M",
		1_234_567_890:     "1.23B",
		4_567_000_000_000: "4.57T",
		-12_400:           "-12.4K",
	} {
		if got := Compact(n); got != want {
			t.Errorf("Compact(%d) = %q, want %q", n, got, want)
		}
	}
}

// PROFILECARD_OUT=dir writes sample banners there, to look at them.
func TestWriteSamples(t *testing.T) {
	dir := os.Getenv("PROFILECARD_OUT")
	if dir == "" {
		t.Skip("PROFILECARD_OUT is not set")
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
	for name, card := range map[string]*Card{
		"card":    {Art: decoded, Title: "Lv 30 Ruby Rose", Rarity: 4},
		"no-card": nil,
	} {
		p := sample(card)
		if card == nil {
			p.Badges, p.Status = nil, nil
		}
		var buf bytes.Buffer
		if err := Render(&buf, p); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLienSign: the faces lack Ⱡ, so the banner draws it itself: printable
// keeps it and it takes an L's width.
func TestLienSign(t *testing.T) {
	f, err := banner.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := banner.Printable(f.NameFont, "12 Ⱡ"); got != "12 Ⱡ" {
		t.Errorf("printable = %q", got)
	}
	if banner.Measure(f.Value, "Ⱡ") != banner.Measure(f.Value, "L") {
		t.Errorf("Ⱡ is not measured as an L")
	}
}
