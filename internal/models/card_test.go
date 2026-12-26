package models

import (
	"strings"
	"testing"

	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestCardIsGrimm pins how a card is told apart from a Grimm: by its
// definition's type. A definition the card library does not know, or one
// written before the type field existed, is a character.
func TestCardIsGrimm(t *testing.T) {
	cards.Cards = map[string]*cards.Card{
		"ruby":    {ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter},
		"beowolf": {ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm},
		"zwei":    {ID: "zwei", Name: "Zwei"},
	}
	t.Cleanup(func() { cards.Cards = nil })

	tests := []struct {
		name string
		card Card
		want bool
	}{
		{name: "a grimm card", card: Card{CardType: "beowolf"}, want: true},
		{name: "a character card", card: Card{CardType: "ruby"}, want: false},
		{name: "an untyped card", card: Card{CardType: "zwei"}, want: false},
		{name: "a card the library does not know", card: Card{CardType: "vanished"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.card.IsGrimm(); got != tt.want {
				t.Errorf("(%s).IsGrimm() = %v, want %v", tt.card.CardType, got, tt.want)
			}
		})
	}
}

func withTestCard(t *testing.T) {
	t.Helper()
	cards.Cards = map[string]*cards.Card{
		"ruby": {
			ID:        "ruby",
			Name:      "Ruby Rose",
			Type:      cards.CardTypeCharacter,
			BaseStats: cards.BaseStats{Health: 200, Aura: 100, Armor: 10, Damage: 30, Healing: 20, Speed: 12},
		},
	}
	t.Cleanup(func() { cards.Cards = nil })
}

// TestEffectiveIVAddsEV pins effective Value as IV + EV, allowed past 100.
// EV is centi: 1500 is +15.00.
func TestEffectiveIVAddsEV(t *testing.T) {
	if got := (&Card{IndividualValue: 98, EffortValue: 1500}).EffectiveIV(); got != 113 {
		t.Errorf("EffectiveIV() = %v, want 113", got)
	}
	if got := (&Card{IndividualValue: 98}).EffectiveIV(); got != 98 {
		t.Errorf("EffectiveIV() with no EV = %v, want 98", got)
	}
	if got := (&Card{IndividualValue: 0, EffortValue: 643}).EV(); got != 6.43 {
		t.Errorf("EV() = %v, want 6.43", got)
	}
}

// TestFormatEV pins the two-decimal rendering of centi-EV.
func TestFormatEV(t *testing.T) {
	for _, tc := range []struct {
		centi int
		want  string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{643, "6.43"},
		{1500, "15.00"},
	} {
		if got := FormatEV(tc.centi); got != tc.want {
			t.Errorf("FormatEV(%d) = %q, want %q", tc.centi, got, tc.want)
		}
	}
}

// TestComputedStatsUseEV pins that stats are computed from effective Value:
// a card at IV 50 with 10 EV fights like a 60% card.
func TestComputedStatsUseEV(t *testing.T) {
	withTestCard(t)

	c := &Card{CardType: "ruby", Level: 10, IndividualValue: 50, EffortValue: 1000, Rarity: 2, Buffs: 1}
	want := cards.ComputeStats(c.Primitive(), 10, 60, 2, 1)
	if got := c.ComputedStats(); got != want {
		t.Errorf("ComputedStats() with IV 50 EV 10 = %+v, want %+v", got, want)
	}
	if c.ComputedStats() == cards.ComputeStats(c.Primitive(), 10, 50, 2, 1) {
		t.Errorf("ComputedStats() ignored EV: stats match a plain 50%% card")
	}
}

// TestStringsShowEV pins the Value line: EV shown only above 0, as
// "(71.23% · EV +6.00)".
func TestStringsShowEV(t *testing.T) {
	withTestCard(t)

	up := &Card{CardType: "ruby", Level: 5, IndividualValue: 71.23, EffortValue: 600}
	if s := up.PartialString(); !strings.Contains(s, "(71.23% · EV +6.00)") {
		t.Errorf("PartialString() = %q, want it to contain %q", s, "(71.23% · EV +6.00)")
	}
	if s := up.FullString(); !strings.Contains(s, "(71.23% · EV +6.00)") {
		t.Errorf("FullString() = %q, want it to contain %q", s, "(71.23% · EV +6.00)")
	}

	fresh := &Card{CardType: "ruby", Level: 5, IndividualValue: 71.23}
	if s := fresh.PartialString(); !strings.Contains(s, "(71.23%)") || strings.Contains(s, "EV") {
		t.Errorf("PartialString() = %q, want %q without any EV mention", s, "(71.23%)")
	}
	if s := fresh.FullString(); strings.Contains(s, "EV") {
		t.Errorf("FullString() = %q, want no EV mention", s)
	}
}

// TestGiveXPStopsAtMaxLevel: no grant, however large, pushes a card past
// MaxCardLevel, and a card there gains nothing more.
func TestGiveXPStopsAtMaxLevel(t *testing.T) {
	c := &Card{Level: MaxCardLevel - 1}
	c.ExperiencePointsThreshold = c.GetNextLevelXP()
	if !c.GiveXP(1 << 40) {
		t.Fatal("a huge grant at level 499 reported no level up")
	}
	if c.Level != MaxCardLevel || c.ExperiencePoints != 0 {
		t.Fatalf("after a huge grant: level %d, xp %d, want level %d, xp 0", c.Level, c.ExperiencePoints, MaxCardLevel)
	}
	if c.GiveXP(1<<40) || c.Level != MaxCardLevel || c.ExperiencePoints != 0 {
		t.Fatalf("a max level card took more XP: level %d, xp %d", c.Level, c.ExperiencePoints)
	}
}

// TestXPBoostIsAFlatMultiplier: a boosted reward is the same roll scaled by
// XPBoostPercent, for cards and players alike, at every level.
func TestXPBoostIsAFlatMultiplier(t *testing.T) {
	// Every roll lands mid range, so plain and boosted roll the same.
	mid := lootkittest.At(0.5)

	for _, lvl := range []int64{1, 50, 250, 499} {
		c := &Card{Level: lvl}
		if plain, boosted := c.GetXPReward(mid, 5, false), c.GetXPReward(mid, 5, true); boosted != plain*XPBoostPercent/100 {
			t.Errorf("card level %d: boosted %d, want %d", lvl, boosted, plain*XPBoostPercent/100)
		}
		p := &Player{Level: lvl}
		if plain, boosted := p.GetXPReward(mid, 1, false), p.GetXPReward(mid, 1, true); boosted != plain*XPBoostPercent/100 {
			t.Errorf("player level %d: boosted %d, want %d", lvl, boosted, plain*XPBoostPercent/100)
		}
	}
}
