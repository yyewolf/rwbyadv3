package lootbox

import (
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Tier is how a box tier rolls: its IV and rarity dists, both folded into
// [0, 100], plus the rarity floor clamping the roll up. Floors: classic none, rare Uncommon,
// special Rare. Clamping keeps the top rarities at the dice's own odds
// where re-rolling would inflate them.
type Tier struct {
	IVDie     lootkit.FloatDist
	RarityDie lootkit.FloatDist
	Floor     int
}

// tier builds a tier from its IV mean and rarity rate. Both rolls are
// reflected into [0, 100]: a roll past a bound folds back near it, so no
// IV piles up on exactly 100.
func tier(ivMean, rarityRate float64, floor int) Tier {
	return Tier{
		IVDie:     lootkit.Reflect(lootkit.NormalFloat(ivMean, 15), 0, 100),
		RarityDie: lootkit.Reflect(lootkit.ExponentialFloat(rarityRate), 0, 100),
		Floor:     floor,
	}
}

var (
	Classic = tier(50, 0.1, 0)
	Rare    = tier(55, 0.09, 1)
	Special = tier(62, 0.08, 2)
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
