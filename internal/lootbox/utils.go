package lootbox

import (
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// Tier is how a box tier rolls: its IV and rarity dice, plus the rarity
// floor clamping the roll up. Floors: classic none, rare Uncommon,
// special Rare. Clamping keeps the top rarities at the dice's own odds
// where re-rolling would inflate them.
type Tier struct {
	IVDie     stats.Dice
	RarityDie stats.Dice
	Floor     int
}

var (
	Classic = Tier{IVDie: stats.NormalLootDie, RarityDie: stats.NormalLootExp, Floor: 0}
	Rare    = Tier{IVDie: stats.RareLootDie, RarityDie: stats.RareLootExp, Floor: 1}
	Special = Tier{IVDie: stats.LimitedLootDie, RarityDie: stats.LimitedLootExp, Floor: 2}
)

// TierOf maps a box row's type to its tier. Every type is a tier since the
// three-tier migration; an unknown type opens like classic.
func TierOf(t models.LootBoxType) Tier {
	switch t {
	case models.LootBoxRare:
		return Rare
	case models.LootBoxSpecial:
		return Special
	default:
		return Classic
	}
}
