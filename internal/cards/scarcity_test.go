package cards

import (
	"strings"
	"testing"
	"time"
)

func TestScarcityInheritance(t *testing.T) {
	cs, err := LoadCards("testdata/valid")
	if err != nil {
		t.Fatal(err)
	}

	base, ok := cs["scarcetest"]
	if !ok {
		t.Fatal("missing card scarcetest")
	}
	summer, ok := cs["scarcetest/summer"]
	if !ok {
		t.Fatal("missing card scarcetest/summer")
	}
	xmas, ok := cs["scarcetest/xmas"]
	if !ok {
		t.Fatal("missing card scarcetest/xmas")
	}

	if got := base.BaseScarcity(); got != 5 {
		t.Fatalf("scarcetest: expected BaseScarcity 5, got %d", got)
	}
	if got := summer.BaseScarcity(); got != 5 {
		t.Fatalf("scarcetest/summer: expected BaseScarcity 5 (inherited), got %d", got)
	}
	if got := xmas.BaseScarcity(); got != 2 {
		t.Fatalf("scarcetest/xmas: expected BaseScarcity 2, got %d", got)
	}

	if _, ok := summer.ReleasedAt(); ok {
		t.Fatal("scarcetest/summer: expected no release date (the parent has none)")
	}
	rt, ok := xmas.ReleasedAt()
	if !ok {
		t.Fatal("scarcetest/xmas: expected a release date")
	}
	want := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if !rt.Equal(want) {
		t.Fatalf("scarcetest/xmas: expected release date %v, got %v", want, rt)
	}

	if got := base.SeasonKind(); got != "" {
		t.Fatalf("scarcetest: expected SeasonKind \"\", got %q", got)
	}
	if got := summer.SeasonKind(); got != "summer" {
		t.Fatalf("scarcetest/summer: expected SeasonKind \"summer\", got %q", got)
	}
	if got := xmas.SeasonKind(); got != "xmas" {
		t.Fatalf("scarcetest/xmas: expected SeasonKind \"xmas\", got %q", got)
	}

	for _, c := range []*Card{base, summer, xmas} {
		if got := c.Base().ID; got != "scarcetest" {
			t.Fatalf("%s: expected Base().ID \"scarcetest\", got %q", c.ID, got)
		}
	}
}

func TestScarcityDefault(t *testing.T) {
	c := &Card{ID: "plain"}
	if got := c.BaseScarcity(); got != 3 {
		t.Fatalf("expected BaseScarcity 3 for a card without the field, got %d", got)
	}
}

func TestValidateScarcity(t *testing.T) {
	valid := &Card{
		ID:        "v",
		Name:      "Valid",
		BaseStats: BaseStats{Health: 100, Aura: 80, Armor: 10, Damage: 30, Speed: 5},
		Attacks: []Attack{
			{ID: "a1", Name: "One", Power: 10, AuraCost: 5},
			{ID: "a2", Name: "Two", Power: 10, Cooldown: 2},
			{ID: "a3", Name: "Three", Power: 10, AuraCost: 5},
			{ID: "a4", Name: "Four", Power: 10, Cooldown: 2},
		},
	}

	tests := []struct {
		name string
		mut  func(c *Card)
		want string
	}{
		{"scarcity too high", func(c *Card) { c.Scarcity = 6 }, "scarcity"},
		{"scarcity negative", func(c *Card) { c.Scarcity = -1 }, "scarcity"},
		{"bad release date", func(c *Card) { c.Released = "2026-13-01" }, "released"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := *valid
			tt.mut(&c)

			err := validate(&c)
			if err == nil {
				t.Fatal("expected an error")
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error to contain %q, got %q", tt.want, err.Error())
			}
		})
	}
}
