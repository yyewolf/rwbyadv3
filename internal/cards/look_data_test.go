package cards

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAttackKindFromData(t *testing.T) {
	if got := AttackKind(&Attack{Name: "Scythe Sweep", Kind: SkillDash}); got != SkillDash {
		t.Errorf("AttackKind = %q, want %q", got, SkillDash)
	}
	if got := AttackKind(&Attack{Name: "Sniper Shot", Kind: SkillRanged}); got != SkillRanged {
		t.Errorf("AttackKind = %q, want %q", got, SkillRanged)
	}

	// An invalid data kind falls back to the heuristic.
	if got := AttackKind(&Attack{Name: "Scythe Sweep", Kind: SkillKind("teleport")}); got != SkillMelee {
		t.Errorf("AttackKind with invalid kind = %q, want %q", got, SkillMelee)
	}
}

func TestBodyAndPaletteFromData(t *testing.T) {
	palette := []string{"#112233", "#445566", "#778899", "#aabbcc"}

	char := &Card{
		ID:   "someones-card",
		Type: CardTypeCharacter,
		Look: &Look{Body: "heavy", Palette: palette},
	}
	if got := BodyOf(char); got != "heavy" {
		t.Errorf("BodyOf = %q, want %q", got, "heavy")
	}
	if got := PaletteOf(char); !slices.Equal(got, palette) {
		t.Errorf("PaletteOf = %v, want %v", got, palette)
	}

	grimm := &Card{
		ID:   "someones-grimm",
		Type: CardTypeGrimm,
		Look: &Look{Body: "flyer", Palette: palette},
	}
	if got := BodyOf(grimm); got != "flyer" {
		t.Errorf("BodyOf = %q, want %q", got, "flyer")
	}
	if got := PaletteOf(grimm); !slices.Equal(got, palette) {
		t.Errorf("PaletteOf = %v, want %v", got, palette)
	}
}

func TestInvalidLookFallsBack(t *testing.T) {
	rubyPalette := []string{"#2b1d24", "#b3122e", "#1c1c22", "#f2d3c0"}

	// An unknown body falls back to the heuristic.
	c := &Card{ID: "ruby", Type: CardTypeCharacter, Look: &Look{Body: "tank"}}
	if got := BodyOf(c); got != "light" {
		t.Errorf("BodyOf(tank) = %q, want %q", got, "light")
	}

	// A character body on a Grimm (and a Grimm body on a character) is invalid.
	if got := BodyOf(&Card{ID: "ruby", Type: CardTypeCharacter, Look: &Look{Body: "beast"}}); got != "light" {
		t.Errorf("BodyOf(beast on character) = %q, want %q", got, "light")
	}
	if got := BodyOf(&Card{ID: "nevermore", Type: CardTypeGrimm, Look: &Look{Body: "heavy"}}); got != "flyer" {
		t.Errorf("BodyOf(heavy on Grimm) = %q, want %q", got, "flyer")
	}

	// Palettes need exactly four #rrggbb colours.
	if got := PaletteOf(&Card{ID: "ruby", Look: &Look{Palette: []string{"#111111", "#222222", "#333333"}}}); !slices.Equal(got, rubyPalette) {
		t.Errorf("PaletteOf(3 colours) = %v, want %v", got, rubyPalette)
	}
	if got := PaletteOf(&Card{ID: "ruby", Look: &Look{Palette: []string{"#111111", "#222222", "#333333", "red"}}}); !slices.Equal(got, rubyPalette) {
		t.Errorf("PaletteOf(non-hex colour) = %v, want %v", got, rubyPalette)
	}
	if got := PaletteOf(&Card{ID: "ruby", Look: &Look{Palette: []string{"#111111", "#222222", "#333333", "#444444", "#555555"}}}); !slices.Equal(got, rubyPalette) {
		t.Errorf("PaletteOf(5 colours) = %v, want %v", got, rubyPalette)
	}
}

func TestVariantInheritsLook(t *testing.T) {
	dir := t.TempDir()

	yml := `id: fam
name: Fam Card
type: character
base_stats:
  health: 100
  aura: 80
  armor: 10
  damage: 30
  healing: 0
  speed: 5
look:
  body: caster
  palette: ["#111111", "#222222", "#333333", "#444444"]
attacks:
  - id: a1
    name: A One
    power: 10
  - id: a2
    name: A Two
    power: 10
  - id: a3
    name: A Three
    power: 10
  - id: a4
    name: A Four
    power: 10
variants:
  - id: fam/alt
    name: Fam Alt
  - id: fam/own
    name: Fam Own
    look:
      body: heavy
      palette: ["#aaaaaa", "#bbbbbb", "#cccccc", "#dddddd"]
`
	if err := os.WriteFile(filepath.Join(dir, "fam.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}

	cards, err := LoadCards(dir)
	if err != nil {
		t.Fatal(err)
	}

	parent, ok := cards["fam"]
	if !ok {
		t.Fatal("missing card fam")
	}
	if got := BodyOf(parent); got != "caster" {
		t.Errorf("BodyOf(parent) = %q, want %q", got, "caster")
	}
	if got := PaletteOf(parent); !slices.Equal(got, []string{"#111111", "#222222", "#333333", "#444444"}) {
		t.Errorf("PaletteOf(parent) = %v", got)
	}

	alt, ok := cards["fam/alt"]
	if !ok {
		t.Fatal("missing card fam/alt")
	}
	if got := BodyOf(alt); got != "caster" {
		t.Errorf("BodyOf(alt) = %q, want the parent's %q", got, "caster")
	}
	if got := PaletteOf(alt); !slices.Equal(got, []string{"#111111", "#222222", "#333333", "#444444"}) {
		t.Errorf("PaletteOf(alt) = %v, want the parent's", got)
	}

	own, ok := cards["fam/own"]
	if !ok {
		t.Fatal("missing card fam/own")
	}
	if got := BodyOf(own); got != "heavy" {
		t.Errorf("BodyOf(own) = %q, want %q", got, "heavy")
	}
	if got := PaletteOf(own); !slices.Equal(got, []string{"#aaaaaa", "#bbbbbb", "#cccccc", "#dddddd"}) {
		t.Errorf("PaletteOf(own) = %v, want the variant's own", got)
	}
}
