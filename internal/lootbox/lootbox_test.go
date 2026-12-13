package lootbox

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestBoxesNeverPickGrimm: the classic boxes only ever yield characters.
// The package vars cache their filtered possibilities on the first pick, so
// each subtest builds a fresh box from the same constructor and picks 200
// times.
func TestBoxesNeverPickGrimm(t *testing.T) {
	grimm := &cards.Card{
		ID:         "beowolf",
		Name:       "Beowolf",
		Type:       cards.CardTypeGrimm,
		Categories: []string{"Grimm", "Classic"},
	}
	character := &cards.Card{ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter}
	hand := map[string]*cards.Card{"beowolf": grimm, "ruby": character}

	boxes := map[string]func() *Lootbox{
		"NormalLootBox":  NewNormalLootbox,
		"RareLootBox":    NewRareLootbox,
		"SpecialLootBox": NewSpecialLootbox,
		"LimitedLootBox": NewLimitedLootbox,
	}

	for name, fresh := range boxes {
		t.Run(name, func(t *testing.T) {
			box := fresh()
			for i := 0; i < 200; i++ {
				picked := box.PickCard(hand)
				if picked.CardType == grimm.ID {
					t.Fatalf("%s picked the grimm card on pick %d", name, i)
				}
			}
		})
	}
}

// TestBoxesPickUntypedCards: cards written before the type field parse with
// an empty type and must still count as characters, or the boxes would have
// nothing to pick.
func TestBoxesPickUntypedCards(t *testing.T) {
	legacy := &cards.Card{ID: "legacy", Name: "Legacy Card"}
	grimm := &cards.Card{ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm}
	hand := map[string]*cards.Card{"legacy": legacy, "beowolf": grimm}

	sawLegacy := false
	box := NewNormalLootbox()
	for i := 0; i < 200; i++ {
		picked := box.PickCard(hand)
		switch picked.CardType {
		case grimm.ID:
			t.Fatalf("normal box picked the grimm card on pick %d", i)
		case legacy.ID:
			sawLegacy = true
		}
	}
	if !sawLegacy {
		t.Fatal("a card without a type must count as a character and stay pickable")
	}
}
