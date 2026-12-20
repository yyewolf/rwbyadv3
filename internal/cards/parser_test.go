package cards

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadValid(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	base, ok := cards["base"]
	if !ok {
		t.Fatal("missing card base")
	}

	if len(base.Attacks) != 4 {
		t.Fatalf("expected 4 attacks, got %d", len(base.Attacks))
	}

	if base.BaseStats.Aura != 80 {
		t.Fatalf("expected aura 80, got %d", base.BaseStats.Aura)
	}

	if base.ScriptSource == "" {
		t.Fatal("expected non-empty ScriptSource")
	}
}

func TestVariantDeepMerge(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	parent, ok := cards["base"]
	if !ok {
		t.Fatal("missing card base")
	}

	variant, ok := cards["base/alt"]
	if !ok {
		t.Fatal("missing card base/alt")
	}

	if variant.BaseStats.Damage != 99 {
		t.Fatalf("expected damage 99, got %d", variant.BaseStats.Damage)
	}

	if variant.BaseStats.Health != parent.BaseStats.Health {
		t.Fatalf("expected health %d, got %d", parent.BaseStats.Health, variant.BaseStats.Health)
	}

	if len(variant.Attacks) != 4 {
		t.Fatalf("expected 4 attacks, got %d", len(variant.Attacks))
	}

	if variant.Attacks[0].ID != "a1" {
		t.Fatalf("expected first attack a1, got %s", variant.Attacks[0].ID)
	}

	if variant.Attacks[0].Power != 10 {
		t.Fatalf("expected power 10, got %d", variant.Attacks[0].Power)
	}

	if variant.Attacks[0].Name != parent.Attacks[0].Name {
		t.Fatalf("expected name %q, got %q", parent.Attacks[0].Name, variant.Attacks[0].Name)
	}

	for i := 1; i < 4; i++ {
		if !reflect.DeepEqual(variant.Attacks[i], parent.Attacks[i]) {
			t.Fatalf("expected attack %d to equal the parent's, got %+v", i, variant.Attacks[i])
		}
	}
}

func TestSemblanceYAMLFields(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	card, ok := cards["sembl"]
	if !ok {
		t.Fatal("missing card sembl")
	}

	sb := card.Semblance
	if sb == nil {
		t.Fatal("expected a semblance")
	}
	if sb.AuraCost != 20 {
		t.Fatalf("expected aura_cost 20, got %d", sb.AuraCost)
	}
	if sb.Power != 50 {
		t.Fatalf("expected power 50, got %d", sb.Power)
	}
	if sb.Heal != 30 {
		t.Fatalf("expected heal 30, got %d", sb.Heal)
	}
	if sb.Stun != 25 {
		t.Fatalf("expected stun 25, got %d", sb.Stun)
	}
	want := []Effect{{Status: "bleed", Target: "foe", Strength: 5, Turns: 2}}
	if !reflect.DeepEqual(sb.Effects, want) {
		t.Fatalf("effects = %+v, want %+v", sb.Effects, want)
	}
}

func TestSemblanceVariantMerge(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	variant, ok := cards["sembl/alt"]
	if !ok {
		t.Fatal("missing card sembl/alt")
	}

	sb := variant.Semblance
	if sb == nil {
		t.Fatal("expected a semblance")
	}
	if sb.Name != "Guarded Burst" {
		t.Fatalf("expected name to be replaced, got %q", sb.Name)
	}
	if sb.Power != 70 {
		t.Fatalf("expected power 70, got %d", sb.Power)
	}
	if sb.AuraCost != 20 {
		t.Fatalf("expected aura_cost 20 from the parent, got %d", sb.AuraCost)
	}
	if sb.Heal != 30 || sb.Stun != 25 {
		t.Fatalf("expected heal 30 and stun 25 from the parent, got %d and %d", sb.Heal, sb.Stun)
	}
	want := []Effect{{Status: "guard", Target: "self", Strength: 30, Turns: 1}}
	if !reflect.DeepEqual(sb.Effects, want) {
		t.Fatalf("effects = %+v, want the variant's %+v", sb.Effects, want)
	}
}

func TestCredits(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	parent, ok := cards["base"]
	if !ok {
		t.Fatal("missing card base")
	}

	want := map[string]string{"author": "Test Author", "image_author": "Test Artist\nSecond Artist"}
	if !reflect.DeepEqual(parent.Credits, want) {
		t.Fatalf("credits = %+v, want %+v", parent.Credits, want)
	}

	// Lines follow the known kinds' order and join a value's several
	// people back together.
	wantLines := []string{
		"Author : Test Author",
		"Image : Test Artist\nSecond Artist",
	}
	if got := parent.CreditLines(); !reflect.DeepEqual(got, wantLines) {
		t.Fatalf("credit lines = %q, want %q", got, wantLines)
	}

	// A variant's credits replace the parent's as a whole, like
	// categories do.
	variant, ok := cards["base/alt"]
	if !ok {
		t.Fatal("missing card base/alt")
	}
	if !reflect.DeepEqual(variant.Credits, map[string]string{"image_author": "Variant Artist"}) {
		t.Fatalf("variant credits = %+v, want the variant's own", variant.Credits)
	}
}

func TestCreditLinesUnknownKind(t *testing.T) {
	card := &Card{Credits: map[string]string{"special_thanks": "The Fans"}}

	want := []string{"Special Thanks : The Fans"}
	if got := card.CreditLines(); !reflect.DeepEqual(got, want) {
		t.Fatalf("credit lines = %q, want %q", got, want)
	}
}

func TestValidateEmptyCredit(t *testing.T) {
	card := &Card{Credits: map[string]string{"author": "   "}}

	err := validate(card)
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "credits.author") {
		t.Fatalf("expected error to contain %q, got %q", "credits.author", err.Error())
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		file string
		want string
	}{
		{"wrong_attack_count.yaml", "4 attacks"},
		{"dup_attack.yaml", "duplicate attack"},
		{"no_aura.yaml", "aura"},
		{"bad_status.yaml", "unknown status"},
		{"bad_state.yaml", "state"},
		{"missing_script_file.yaml", "script"},
		{"semblance_bad_effect.yaml", "semblance: unknown status"},
		{"semblance_buff_without_stat.yaml", "semblance: status \"buff\" requires a stat"},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			_, err := loadCardFile(filepath.Join("testdata", "invalid", tt.file))
			if err == nil {
				t.Fatalf("expected an error for %s", tt.file)
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error to contain %q, got %q", tt.want, err.Error())
			}
		})
	}
}

func TestValidateNeedsFreeAttack(t *testing.T) {
	card := &Card{
		ID:        "no-free",
		Name:      "No Free Attack",
		BaseStats: BaseStats{Health: 100, Aura: 80, Armor: 10, Damage: 30, Speed: 5},
		Attacks: []Attack{
			{ID: "a1", Name: "One", Power: 10, AuraCost: 5},
			{ID: "a2", Name: "Two", Power: 10, Cooldown: 2},
			{ID: "a3", Name: "Three", Power: 10, AuraCost: 5},
			{ID: "a4", Name: "Four", Power: 10, Cooldown: 2},
		},
	}

	err := validate(card)
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "free attack") {
		t.Fatalf("expected error to contain %q, got %q", "free attack", err.Error())
	}
}

func TestRealCards(t *testing.T) {
	if _, err := LoadCards("../../cards/yml"); err != nil {
		t.Fatal(err)
	}
}

func TestLootable(t *testing.T) {
	cards, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	// Unset counts as lootable.
	if !cards["base"].IsLootable() {
		t.Fatal("expected base to be lootable by default")
	}

	// lootable: false marks the whole family...
	if cards["lootable"].IsLootable() {
		t.Fatal("expected lootable to be false")
	}
	if cards["lootable/inherited"].IsLootable() {
		t.Fatal("expected the variant to inherit lootable: false")
	}
	// ...and a variant can opt back in.
	if !cards["lootable/optin"].IsLootable() {
		t.Fatal("expected the variant's lootable: true to win")
	}
}
