package lootbox

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// TestTierOf pins which tier each box type opens with. The old Grimm
// names and limited keep their tier until the migration folds them away,
// and an unknown type opens like classic.
func TestTierOf(t *testing.T) {
	tests := []struct {
		boxType models.LootBoxType
		want    Tier
	}{
		{models.LootBoxClassic, Classic},
		{models.LootBoxClassicGrimm, Classic},
		{models.LootBoxRare, Rare},
		{models.LootBoxRareGrimm, Rare},
		{models.LootBoxSpecial, Special},
		{models.LootBoxLimited, Special},
		{"mystery", Classic},
	}
	for _, tt := range tests {
		if got := TierOf(tt.boxType); got != tt.want {
			t.Errorf("TierOf(%q) = %+v, want %+v", tt.boxType, got, tt.want)
		}
	}
}

// TestRollBuildsInventoryCard: a roll is a level-1 available inventory
// card of the picked card type, with a fresh XP threshold.
func TestRollBuildsInventoryCard(t *testing.T) {
	stats.Seed(1)

	c := Roll(Classic, &cards.Card{ID: "ruby", Name: "Ruby Rose"})
	if c.CardType != "ruby" {
		t.Errorf("rolled card type %q, want ruby", c.CardType)
	}
	if c.Level != 1 || !c.Available || c.Metadata.Location != "inventory" {
		t.Errorf("rolled %+v, want a level-1 available inventory card", c)
	}
	if c.ExperiencePointsThreshold != c.GetNextLevelXP() {
		t.Errorf("XP threshold %d, want %d", c.ExperiencePointsThreshold, c.GetNextLevelXP())
	}
	if c.IndividualValue < 0 || c.IndividualValue > 100 {
		t.Errorf("IV %.1f outside 0..100", c.IndividualValue)
	}
	if c.Rarity < 0 || c.Rarity > 5 {
		t.Errorf("rarity %d outside 0..5", c.Rarity)
	}
}
