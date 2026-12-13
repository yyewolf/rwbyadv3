package lootbox

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/stats"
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

// TestGrimmBoxesOnlyPickGrimm: the two Grimm boxes only ever yield Grimm
// cards. Each subtest builds a fresh box from the same constructor as the
// package var and picks 200 times.
func TestGrimmBoxesOnlyPickGrimm(t *testing.T) {
	grimm := &cards.Card{
		ID:         "beowolf",
		Name:       "Beowolf",
		Type:       cards.CardTypeGrimm,
		Categories: []string{"Grimm", "Classic"},
	}
	character := &cards.Card{ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter}
	hand := map[string]*cards.Card{"beowolf": grimm, "ruby": character}

	boxes := map[string]func() *Lootbox{
		"ClassicGrimmLootBox": NewClassicGrimmLootbox,
		"RareGrimmLootBox":    NewRareGrimmLootbox,
	}

	for name, fresh := range boxes {
		t.Run(name, func(t *testing.T) {
			box := fresh()
			for i := 0; i < 200; i++ {
				picked := box.PickCard(hand)
				if picked.CardType != grimm.ID {
					t.Fatalf("%s picked %s on pick %d, want a grimm card", name, picked.CardType, i)
				}
			}
		})
	}
}

// TestGrimmBoxesDice pins which dice each Grimm box rolls: the classic Grimm
// box uses the normal box dice, the rare Grimm box the rare ones, like their
// character counterparts.
func TestGrimmBoxesDice(t *testing.T) {
	tests := []struct {
		name      string
		fresh     func() *Lootbox
		ivDie     stats.Dice
		rarityDie stats.Dice
	}{
		{"classic grimm box", NewClassicGrimmLootbox, stats.NormalLootDie, stats.NormalLootExp},
		{"rare grimm box", NewRareGrimmLootbox, stats.RareLootDie, stats.RareLootExp},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			box := tt.fresh()

			if box.ivDie != tt.ivDie {
				t.Errorf("%s rolls the wrong IV die", tt.name)
			}
			if box.rarityDie != tt.rarityDie {
				t.Errorf("%s rolls the wrong rarity die", tt.name)
			}
		})
	}
}
