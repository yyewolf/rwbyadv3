// Package shop is what the shop sells: its items, their prices, and buying
// them. The /shop command and the Activity both sell through it.
package shop

import (
	"errors"
	"strconv"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Item is something the shop sells.
type Item string

const (
	ItemXPBoost     Item = "xp_boost"
	ItemBoxes       Item = "boxes"
	ItemRareBoxes   Item = "rare_boxes"
	ItemBoxExchange Item = "box_exchange"
	ItemBackpack    Item = "backpack"
	ItemSpecialBox  Item = "special_box"
)

// Items is every item the shop sells, in display order.
var Items = []Item{
	ItemXPBoost,
	ItemBoxes,
	ItemRareBoxes,
	ItemBoxExchange,
	ItemBackpack,
	ItemSpecialBox,
}

// Prices and pack sizes. Box items come in packs; every other amount buys
// one unit, except xp_boost where an amount is a number of hours.
const (
	XPBoostPricePerHour = int64(325)
	BoxesPackSize       = int64(2)
	BoxesPackPrice      = int64(1750)
	RareBoxesPackSize   = int64(3)
	RareBoxesPackPrice  = int64(5000)
	SpecialBoxPrice     = int64(5)  // Dust crystals
	ExchangeCost        = int64(10) // classic boxes per rare box
	BackpackPricePer    = int64(12000)
	BackpackPriceFlat   = int64(5000)
)

// Currency is what an item is paid in.
type Currency int

const (
	CurrencyLiens Currency = iota
	CurrencyDust
	CurrencyNone
)

var errUnknownItem = errors.New("unknown shop item")

// ErrBadAmount reports an amount below 1.
var ErrBadAmount = errors.New("bad amount")

// CurrencyOf returns what item is paid in.
func CurrencyOf(item Item) Currency {
	switch item {
	case ItemSpecialBox:
		return CurrencyDust
	case ItemBoxExchange:
		return CurrencyNone
	case ItemXPBoost, ItemBoxes, ItemRareBoxes, ItemBackpack:
		return CurrencyLiens
	default:
		panic(errUnknownItem)
	}
}

// Price returns what one amount of item costs, in the item's currency.
// backpackLevel is the player's current number of box slots.
func Price(item Item, amount int64, backpackLevel int64) (int64, error) {
	if item != ItemBackpack && amount < 1 {
		return 0, ErrBadAmount
	}

	switch item {
	case ItemXPBoost:
		return XPBoostPricePerHour * amount, nil
	case ItemBoxes:
		return BoxesPackPrice * amount, nil
	case ItemRareBoxes:
		return RareBoxesPackPrice * amount, nil
	case ItemBoxExchange:
		return 0, nil
	case ItemBackpack:
		return BackpackPricePer*backpackLevel + BackpackPriceFlat, nil
	case ItemSpecialBox:
		return SpecialBoxPrice * amount, nil
	default:
		return 0, errUnknownItem
	}
}

// BoxesGained returns how many boxes one purchase amount of item grants.
func BoxesGained(item Item) int64 {
	switch item {
	case ItemBoxes:
		return BoxesPackSize
	case ItemRareBoxes:
		return RareBoxesPackSize
	case ItemSpecialBox:
		return 1
	default:
		return 0
	}
}

// BoxTypeOf maps a box item to the loot box type it grants.
func BoxTypeOf(item Item) (models.LootBoxType, error) {
	switch item {
	case ItemBoxes:
		return models.LootBoxClassic, nil
	case ItemRareBoxes:
		return models.LootBoxRare, nil
	case ItemSpecialBox:
		return models.LootBoxSpecial, nil
	default:
		return "", errUnknownItem
	}
}

// BoxesFit reports whether gained more boxes still fit in the backpack:
// the boxes a player holds may never exceed their number of box slots.
func BoxesFit(currentBoxes int64, gained int64, backpackLevel int64) bool {
	return currentBoxes+gained <= backpackLevel
}

// ExchangeNeed returns how many classic boxes one exchange amount consumes.
func ExchangeNeed(amount int64) int64 {
	return ExchangeCost * amount
}

// BoostEnd returns when buying hours of XP boost ends. An already active
// boost extends from its current end, not from now.
func BoostEnd(currentEnd time.Time, active bool, now time.Time, hours int64) time.Time {
	start := now
	if active {
		start = currentEnd
	}
	return start.Add(time.Duration(hours) * time.Hour)
}

// Name is how the shop names an item, in its choices and its price list.
func Name(item Item) string {
	switch item {
	case ItemXPBoost:
		return "XP boost (1 hour)"
	case ItemBoxes:
		return "Classic boxes (x" + itoa(BoxesPackSize) + ")"
	case ItemRareBoxes:
		return "Rare boxes (x" + itoa(RareBoxesPackSize) + ")"
	case ItemBoxExchange:
		return "Box exchange (" + itoa(ExchangeCost) + " classic for 1 rare)"
	case ItemBackpack:
		return "Backpack extension (+1 box slot)"
	case ItemSpecialBox:
		return "Special box"
	}
	return string(item)
}

// PriceTag is an item's price for one unit, as the price list shows it.
// backpackLevel is the player's current number of box slots.
func PriceTag(item Item, backpackLevel int64) string {
	price, err := Price(item, 1, backpackLevel)
	if err != nil {
		return "?"
	}
	switch CurrencyOf(item) {
	case CurrencyLiens:
		return "**" + itoa(price) + "**Ⱡ"
	case CurrencyDust:
		return "**" + itoa(price) + "** ✨ Dust"
	default:
		return "free"
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
