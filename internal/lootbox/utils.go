package lootbox

import (
	"github.com/yyewolf/rwbyadv3/internal/filters"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// Special and limited boxes may carry a CardTypeID: opening one then yields
// exactly that card. Boxes granted without a card type roll any card, like
// the classic ones; only their dice differ.
var (
	NormalLootBox = NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.All(),
			),
		),
		WithIVDie(stats.NormalLootDie),
		WithRarityDie(stats.NormalLootExp),
	)

	RareLootBox = NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.All(),
			),
		),
		WithIVDie(stats.RareLootDie),
		WithRarityDie(stats.RareLootExp),
	)

	SpecialLootBox = NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.All(),
			),
		),
		WithIVDie(stats.LimitedLootDie),
		WithRarityDie(stats.LimitedLootExp),
	)

	LimitedLootBox = NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.All(),
			),
		),
		WithIVDie(stats.LimitedLootDie),
		WithRarityDie(stats.LimitedLootExp),
	)
)
