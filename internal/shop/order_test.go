package shop

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestCheckOrderRefusesACardNotOut: a special box cannot be bought for a
// card the boxes hold back.
func TestCheckOrderRefusesACardNotOut(t *testing.T) {
	before := cards.Cards
	t.Cleanup(func() { cards.Cards = before })
	held := false
	cards.Cards = map[string]*cards.Card{
		"out":  {ID: "out", Name: "Out"},
		"held": {ID: "held", Name: "Held", Lootable: &held},
	}

	if _, msg := CheckOrder(ItemSpecialBox, 1, "out"); msg != "" {
		t.Errorf("a card that is out was refused: %s", msg)
	}
	if _, msg := CheckOrder(ItemSpecialBox, 1, "held"); msg == "" {
		t.Error("a held back card was sold")
	}
}
