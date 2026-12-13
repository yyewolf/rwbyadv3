package models

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestCardIsGrimm pins how a card is told apart from a Grimm: by its
// definition's type. A definition the card library does not know, or one
// written before the type field existed, is a character.
func TestCardIsGrimm(t *testing.T) {
	cards.Cards = map[string]*cards.Card{
		"ruby":    {ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter},
		"beowolf": {ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm},
		"zwei":    {ID: "zwei", Name: "Zwei"},
	}
	t.Cleanup(func() { cards.Cards = nil })

	tests := []struct {
		name string
		card Card
		want bool
	}{
		{name: "a grimm card", card: Card{CardType: "beowolf"}, want: true},
		{name: "a character card", card: Card{CardType: "ruby"}, want: false},
		{name: "an untyped card", card: Card{CardType: "zwei"}, want: false},
		{name: "a card the library does not know", card: Card{CardType: "vanished"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.card.IsGrimm(); got != tt.want {
				t.Errorf("(%s).IsGrimm() = %v, want %v", tt.card.CardType, got, tt.want)
			}
		})
	}
}
