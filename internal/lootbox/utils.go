package lootbox

import (
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/filters"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// The box types share two card filters: the character boxes never yield
// Grimm, and the Grimm boxes only do (IsType counts an empty type as a
// character). Each Grimm box keeps the dice of its character counterpart:
// v2 has no Rare-category Grimm, so both take any Grimm. Special and limited
// boxes may carry a CardTypeID: opening one then yields exactly that card.
// Boxes granted without a card type roll any card that passes the filter;
// only their dice differ.
//
// The constructors exist so a fresh box can be built with the same dice and
// filter as the package vars, whose filtered possibilities are cached on the
// first pick.

func NewNormalLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeCharacter),
			),
		),
		WithIVDie(stats.NormalLootDie),
		WithRarityDie(stats.NormalLootExp),
	)
}

func NewClassicGrimmLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeGrimm),
			),
		),
		WithIVDie(stats.NormalLootDie),
		WithRarityDie(stats.NormalLootExp),
	)
}

func NewRareLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeCharacter),
			),
		),
		WithIVDie(stats.RareLootDie),
		WithRarityDie(stats.RareLootExp),
	)
}

func NewRareGrimmLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeGrimm),
			),
		),
		WithIVDie(stats.RareLootDie),
		WithRarityDie(stats.RareLootExp),
	)
}

func NewSpecialLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeCharacter),
			),
		),
		WithIVDie(stats.LimitedLootDie),
		WithRarityDie(stats.LimitedLootExp),
	)
}

func NewLimitedLootbox() *Lootbox {
	return NewLootbox(
		WithFilter(
			filters.NewFilter(
				filters.IsType(cards.CardTypeCharacter),
			),
		),
		WithIVDie(stats.LimitedLootDie),
		WithRarityDie(stats.LimitedLootExp),
	)
}

var (
	NormalLootBox  = NewNormalLootbox()
	RareLootBox    = NewRareLootbox()
	SpecialLootBox = NewSpecialLootbox()
	LimitedLootBox = NewLimitedLootbox()

	ClassicGrimmLootBox = NewClassicGrimmLootbox()
	RareGrimmLootBox    = NewRareGrimmLootbox()
)
