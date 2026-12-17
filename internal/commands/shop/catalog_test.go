package shop

import (
	"errors"
	"testing"
)

// Every item is named, priced and, when one click can buy it, fits on the
// single row of Buy buttons /shop view shows (Discord allows 5 per row).
func TestCatalogDrivesTheShop(t *testing.T) {
	if got := len(itemChoices()); got != len(Items) {
		t.Fatalf("%d choices for %d items", got, len(Items))
	}

	buttons := 0
	for _, item := range Items {
		if Name(item) == string(item) {
			t.Errorf("%s has no display name", item)
		}
		if PriceTag(item, 1) == "?" {
			t.Errorf("%s has no price", item)
		}
		if item == ItemSpecialBox {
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

func TestRefusals(t *testing.T) {
	for _, err := range []error{errNotEnoughLiens, errNotEnoughStars, errBackpackFull, errNotEnoughBoxes} {
		if _, ok := Refusal(err); !ok {
			t.Errorf("%v is not explained to the player", err)
		}
	}
	if _, ok := Refusal(errors.New("db down")); ok {
		t.Error("an unexpected error is explained as a Refusal")
	}
}
