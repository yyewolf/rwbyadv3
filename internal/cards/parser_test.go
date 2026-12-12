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
