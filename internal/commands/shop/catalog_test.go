package shop

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/shop"
)

// Every item is named, priced and, when one click can buy it, fits on the
// single row of Buy buttons /shop view shows (Discord allows 5 per row).
func TestCatalogDrivesTheShop(t *testing.T) {
	if got := len(itemChoices()); got != len(shop.Items) {
		t.Fatalf("%d choices for %d items", got, len(shop.Items))
	}

	buttons := 0
	for _, item := range shop.Items {
		if shop.Name(item) == string(item) {
			t.Errorf("%s has no display name", item)
		}
		if shop.PriceTag(item, 1) == "?" {
			t.Errorf("%s has no price", item)
		}
		if item == shop.ItemSpecialBox {
			continue
		}
		buttons++
		if label := buttonLabel(item); label == string(item) || len(label) > 80 {
			t.Errorf("%s has a bad button label %q", item, label)
		}
	}
	if buttons > 5 {
		t.Errorf("%d Buy buttons do not fit on one row", buttons)
	}
}
