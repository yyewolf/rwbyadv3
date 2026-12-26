package lootbox

import (
	"math"
	"testing"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// mustTime parses a pinned date at UTC midnight, the shape every test
// hands to the pick and the newness rule.
func mustTime(t *testing.T, date string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestEffectiveScarcity pins the fading newness boost: +2 scarcity for
// the first 14 days after released (day 0 to 13), +1 for the next 7
// (day 14 to 20), then nothing, capped at 5.
func TestEffectiveScarcity(t *testing.T) {
	new := &cards.Card{ID: "new", Name: "New", Scarcity: 3, Released: "2026-12-01"}
	tests := []struct {
		day  string
		want int
	}{
		{"2026-12-01", 5},
		{"2026-12-14", 5},
		{"2026-12-15", 4},
		{"2026-12-21", 4},
		{"2026-12-22", 3},
	}
	for _, tt := range tests {
		if got := EffectiveScarcity(new, mustTime(t, tt.day)); got != tt.want {
			t.Errorf("EffectiveScarcity on %s = %d, want %d", tt.day, got, tt.want)
		}
	}

	// A base scarcity of 4 caps at 5.
	big := &cards.Card{ID: "big", Name: "Big", Scarcity: 4, Released: "2026-12-01"}
	if got := EffectiveScarcity(big, mustTime(t, "2026-12-01")); got != 5 {
		t.Errorf("EffectiveScarcity(base 4, day 0) = %d, want 5 (capped)", got)
	}

	// Without a release date the card keeps its base scarcity forever.
	old := &cards.Card{ID: "old", Name: "Old", Scarcity: 2}
	if got := EffectiveScarcity(old, mustTime(t, "2026-12-01")); got != 2 {
		t.Errorf("EffectiveScarcity(released unset) = %d, want 2", got)
	}
}

// TestInSeason pins the season windows at their edges, and that kinds
// outside the table never count as in season.
func TestInSeason(t *testing.T) {
	tests := []struct {
		kind string
		day  string
		want bool
	}{
		{"xmas", "2026-01-06", true},
		{"xmas", "2026-01-07", false},
		{"summer", "2026-07-01", true},
		{"birthday", "2026-07-15", false},
		{"brand-new-kind", "2026-07-15", false},
	}
	for _, tt := range tests {
		if got := InSeason(tt.kind, mustTime(t, tt.day)); got != tt.want {
			t.Errorf("InSeason(%q, %s) = %v, want %v", tt.kind, tt.day, got, tt.want)
		}
	}
}

// TestPickWeights pins the two-step pick's step 1: a scarcity-1 family
// is picked 8 times as often as a scarcity-5 one, i.e. 0.80 of the
// draws, no matter how many variants each side has.
func TestPickWeights(t *testing.T) {
	common := &cards.Card{ID: "common", Name: "Common", Scarcity: 1}
	rare := &cards.Card{ID: "rare", Name: "Rare", Scarcity: 5}
	cs := map[string]*cards.Card{"common": common, "rare": rare}

	now := mustTime(t, "2026-03-01")
	seed(1)

	const n = 40_000
	hits := 0
	for range n {
		if Pick(seeded, cs, "", now).ID == "common" {
			hits++
		}
	}
	share := float64(hits) / n
	if math.Abs(share-0.80) > 0.01 {
		t.Errorf("scarcity-1 family share = %.4f, want 0.80 ± 0.01", share)
	}
}

// TestPickFamilyNotVariantCount pins step 1 picking families, not
// variants: a family with a base and 4 in-season variants has the same
// chance as a family with a base only.
func TestPickFamilyNotVariantCount(t *testing.T) {
	a := &cards.Card{ID: "a", Name: "A", Scarcity: 3}
	b := &cards.Card{ID: "b", Name: "B", Scarcity: 3}
	cs := map[string]*cards.Card{"a": a, "b": b}

	// Four in-season variants of a. Family membership comes from Parent,
	// so any id ending in /summer works.
	for _, id := range []string{"a/summer", "a2/summer", "a3/summer", "a4/summer"} {
		cs[id] = &cards.Card{ID: id, Name: id, Scarcity: 3, Parent: a}
	}

	now := mustTime(t, "2026-07-15")
	seed(1)

	const n = 40_000
	familyA := 0
	for range n {
		if Pick(seeded, cs, "", now).Base().ID == "a" {
			familyA++
		}
	}
	share := float64(familyA) / n
	if math.Abs(share-0.50) > 0.01 {
		t.Errorf("family A share = %.4f, want 0.50 ± 0.01 (a family is one weight, not one per variant)", share)
	}
}

// TestPickSeasonal pins seasonal eligibility: tier picks see a summer
// variant only during summer, set picks see it all year.
func TestPickSeasonal(t *testing.T) {
	x := &cards.Card{ID: "x", Name: "X", Scarcity: 3, Categories: []string{"S"}}
	summer := &cards.Card{ID: "x/summer", Name: "X Summer", Scarcity: 3, Parent: x, Categories: []string{"S"}}
	cs := map[string]*cards.Card{"x": x, "x/summer": summer}

	const n = 20_000

	// Out of season a tier pick never returns the variant.
	now := mustTime(t, "2026-03-01")
	seed(1)
	for range n {
		if Pick(seeded, cs, "", now).ID == "x/summer" {
			t.Fatal("a tier pick on 2026-03-01 returned the summer variant")
		}
	}

	// In season it does.
	now = mustTime(t, "2026-07-15")
	seed(1)
	saw := false
	for range n {
		if Pick(seeded, cs, "", now).ID == "x/summer" {
			saw = true
			break
		}
	}
	if !saw {
		t.Fatal("a tier pick on 2026-07-15 never returned the summer variant")
	}

	// A set pick ignores the season: the variant is part of what makes
	// the set box worth having.
	now = mustTime(t, "2026-03-01")
	seed(1)
	saw = false
	for range n {
		if Pick(seeded, cs, "S", now).ID == "x/summer" {
			saw = true
			break
		}
	}
	if !saw {
		t.Fatal("a set pick on 2026-03-01 never returned the summer variant")
	}
}

// TestPickSetFallback: a set that no card carries falls back to an
// any-card pick instead of returning nothing.
func TestPickSetFallback(t *testing.T) {
	cs := map[string]*cards.Card{
		"a": {ID: "a", Name: "A", Scarcity: 3},
		"b": {ID: "b", Name: "B", Scarcity: 3},
	}

	if got := Pick(seeded, cs, "no-such-set", mustTime(t, "2026-03-01")); got == nil {
		t.Fatal("Pick with an unknown set returned nil, want a fallback card")
	}
}

// TestOpenBoxCardFallback: a box granted for a card yields exactly that
// card while it exists; a vanished card falls back to an any-card pick
// instead of panicking.
func TestOpenBoxCardFallback(t *testing.T) {
	x := &cards.Card{ID: "x", Name: "X", Scarcity: 3}
	cs := map[string]*cards.Card{"x": x}
	now := mustTime(t, "2026-03-01")

	id := "x"
	if got := OpenBox(seeded, &models.LootBox{Type: models.LootBoxSpecial, CardTypeID: &id}, cs, now); got == nil || got.CardType != "x" {
		t.Errorf("card box for x yielded %+v, want the x card", got)
	}

	gone := "gone"
	if got := OpenBox(seeded, &models.LootBox{Type: models.LootBoxSpecial, CardTypeID: &gone}, cs, now); got == nil || got.CardType != "x" {
		t.Errorf("card box for a vanished card yielded %+v, want a fallback card", got)
	}
}

// TestPickSkipsUnlootable pins lootable: false: a tier pick and a set
// pick never return an unlootable card, a set only unlootable cards
// carry falls back to an any-card pick, and a card box granted for the
// card still yields it (an explicit grant is not a pick).
func TestPickSkipsUnlootable(t *testing.T) {
	no := false
	x := &cards.Card{ID: "x", Name: "X", Scarcity: 3, Categories: []string{"S"}, Lootable: &no}
	y := &cards.Card{ID: "y", Name: "Y", Scarcity: 3, Categories: []string{"S"}}
	z := &cards.Card{ID: "z", Name: "Z", Scarcity: 3}
	cs := map[string]*cards.Card{"x": x, "y": y, "z": z}

	now := mustTime(t, "2026-03-01")
	seed(1)
	for range 20_000 {
		if got := Pick(seeded, cs, "", now); got.ID == "x" {
			t.Fatal("a tier pick returned the unlootable card x")
		}
		if got := Pick(seeded, cs, "S", now); got.ID == "x" {
			t.Fatal("a set pick returned the unlootable card x")
		}
	}

	// With x out of the pool the set pick still finds y.
	if got := Pick(seeded, cs, "S", now); got.ID != "y" {
		t.Fatalf("set pick for S yielded %+v, want y", got)
	}

	// A set only unlootable cards carry falls back to an any-card pick.
	if got := Pick(seeded, map[string]*cards.Card{"x": x, "z": z}, "S", now); got == nil || got.ID != "z" {
		t.Fatalf("set pick over only unlootable members yielded %+v, want the fallback card z", got)
	}

	// A card box is an explicit grant: it yields the unlootable card.
	id := "x"
	if got := OpenBox(seeded, &models.LootBox{Type: models.LootBoxSpecial, CardTypeID: &id}, cs, now); got == nil || got.CardType != "x" {
		t.Errorf("card box for the unlootable x yielded %+v, want the x card", got)
	}
}

// TestFloors pins the rarity floors: a rare box never yields a Common
// and a special box never below Rare. Clamping, not re-rolling: the
// Legendary and Collector shares stay the dice's own.
func TestFloors(t *testing.T) {
	c := &cards.Card{ID: "c", Name: "C", Scarcity: 3}

	seed(1)
	for range 20_000 {
		if got := Roll(seeded, Rare, c); got.Rarity < 1 {
			t.Fatalf("rare box rolled rarity %d, floor is 1", got.Rarity)
		}
	}

	seed(1)
	for range 20_000 {
		if got := Roll(seeded, Special, c); got.Rarity < 2 {
			t.Fatalf("special box rolled rarity %d, floor is 2", got.Rarity)
		}
	}
}

// TestPickTableOrder builds the pick table from the same map many times:
// map order must never leak into the table, or seeded picks would drift.
func TestPickTableOrder(t *testing.T) {
	cs := map[string]*cards.Card{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		cs[id] = &cards.Card{ID: id, Name: id, Scarcity: 1 + len(cs)%5}
	}
	now := mustTime(t, "2026-03-01")
	want := lootkit.Explain(pickTable(cs, "", now))
	for range 20 {
		if got := lootkit.Explain(pickTable(cs, "", now)); got != want {
			t.Fatalf("pick table changed between builds:\n%s\nwant:\n%s", got, want)
		}
	}
}

// TestPickEmpty: no eligible card is a nil pick, never a panic.
func TestPickEmpty(t *testing.T) {
	now := mustTime(t, "2026-03-01")
	if pickTable(nil, "", now) != nil {
		t.Error("pickTable over no cards is not nil")
	}
	if got := Pick(seeded, nil, "", now); got != nil {
		t.Errorf("Pick over no cards = %v, want nil", got)
	}
	if got := Pick(seeded, nil, "no-such-set", now); got != nil {
		t.Errorf("set Pick over no cards = %v, want nil", got)
	}
}
