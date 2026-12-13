package cards

import (
	"slices"
	"sync"
	"testing"
)

func TestAttackKindKeywords(t *testing.T) {
	cases := []struct {
		name string
		want SkillKind
	}{
		{"Crescent Rose Shot", SkillRanged},
		{"Leap Strike", SkillDash},
		{"Slash", SkillMelee},
	}
	for _, c := range cases {
		if got := AttackKind(&Attack{Name: c.name}); got != c.want {
			t.Errorf("AttackKind(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBodyOfOverrides(t *testing.T) {
	cases := []struct {
		id   string
		typ  CardType
		want string
	}{
		{"ruby", CardTypeCharacter, "light"},
		{"yang", CardTypeCharacter, "heavy"},
		{"nevermore", CardTypeGrimm, "flyer"},
		{"beowolf", CardTypeGrimm, "beast"},
	}
	for _, c := range cases {
		if got := BodyOf(&Card{ID: c.id, Type: c.typ}); got != c.want {
			t.Errorf("BodyOf(%q) = %q, want %q", c.id, got, c.want)
		}
	}
}

func TestPaletteOfMainCast(t *testing.T) {
	got := PaletteOf(&Card{ID: "ruby"})
	want := []string{"#2b1d24", "#b3122e", "#1c1c22", "#f2d3c0"}
	if !slices.Equal(got, want) {
		t.Errorf("PaletteOf(ruby) = %v, want %v", got, want)
	}
}

func TestPaletteOfConcurrent(t *testing.T) {
	ids := []string{"ruby", "yang", "adam", "ruby/no-such-variant"}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := ids[i%len(ids)]
			if p := PaletteOf(&Card{ID: id}); len(p) != 4 {
				t.Errorf("PaletteOf(%q) returned %d colours, want 4", id, len(p))
			}
		}(i)
	}
	wg.Wait()
}
