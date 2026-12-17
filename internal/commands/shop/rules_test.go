package shop

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the shop: every item's currency, price, boxes and box
// type, the amount limits, the backpack's price curve and the XP boost.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	currencies := map[Currency]string{CurrencyLiens: "liens", CurrencyGoldStars: "gold stars", CurrencyNone: "none"}

	b.Section("Items: currency, price for 1 and 5, boxes per amount, box type")
	for _, it := range Items {
		p1, _ := Price(it, 1, 1)
		p5, _ := Price(it, 5, 1)
		bt, err := BoxTypeOf(it)
		box := string(bt)
		if err != nil {
			box = "-"
		}
		b.Rule(string(it), fmt.Sprintf("%s %d %d, %d box(es), %s", currencies[CurrencyOf(it)], p1, p5, BoxesGained(it), box))
	}
	_, err := Price(ItemBoxes, 0, 1)
	b.Rule("amount 0 is refused", err == ErrBadAmount)
	b.Rule("max amount per purchase", MaxAmount)

	b.Section("Backpack extension price by current box slots")
	for _, lvl := range []int64{1, 2, 3, 5, 10, 20} {
		p, _ := Price(ItemBackpack, 1, lvl)
		b.Rule(fmt.Sprint("slots ", lvl), p)
	}

	b.Section("Box slots")
	b.Rule("3 held + 2 gained fit in 5 slots", BoxesFit(3, 2, 5))
	b.Rule("3 held + 3 gained fit in 5 slots", BoxesFit(3, 3, 5))
	b.Rule("classic boxes per exchanged rare box", ExchangeNeed(1))

	b.Section("XP boost")
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	b.Rule("3h bought with no boost ends", BoostEnd(time.Time{}, false, now, 3).Sub(now))
	b.Rule("3h bought with 1h left ends in", BoostEnd(now.Add(time.Hour), true, now, 3).Sub(now))

	rulebook.Check(t, "rules", b)
}
