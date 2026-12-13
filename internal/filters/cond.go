package filters

import (
	"slices"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

func All() SingleFilter {
	return func(card *cards.Card) bool {
		return true
	}
}

// IsType matches cards of one type. An empty type (cards written before the
// type field existed) counts as a character.
func IsType(t cards.CardType) SingleFilter {
	return func(card *cards.Card) bool {
		if card.Type == "" {
			return t == cards.CardTypeCharacter
		}
		return card.Type == t
	}
}

func HasCategory(category string) SingleFilter {
	return func(card *cards.Card) bool {
		return slices.Contains(card.Categories, category)
	}
}

func OnlyCategoryIs(category string) SingleFilter {
	return func(card *cards.Card) bool {
		return len(card.Categories) == 1 && card.Categories[0] == category
	}
}
