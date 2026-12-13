package admin

import (
	"slices"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

func TestCardTypeChoices(t *testing.T) {
	previous := cards.Cards
	t.Cleanup(func() { cards.Cards = previous })

	cards.Cards = map[string]*cards.Card{
		"ruby":     {ID: "ruby", Name: "Ruby Rose"},
		"weiss":    {ID: "weiss", Name: "Weiss Schnee"},
		"ruby/sum": {ID: "ruby/sum", Name: "Ruby (Summer)"},
		"grimm":    {ID: "grimm", Name: "Beowolf"},
	}

	choiceValues := func(choices []discord.AutocompleteChoice) []string {
		values := make([]string, 0, len(choices))
		for _, c := range choices {
			if s, ok := c.(discord.AutocompleteChoiceString); ok {
				values = append(values, s.Value)
			}
		}
		return values
	}

	t.Run("empty query lists every card", func(t *testing.T) {
		choices := cardTypeChoices("")
		if len(choices) != 4 {
			t.Fatalf("got %d choices, want 4", len(choices))
		}
	})

	t.Run("matches on id", func(t *testing.T) {
		got := choiceValues(cardTypeChoices("rub"))
		want := []string{"ruby", "ruby/sum"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("matches on name, case-insensitive", func(t *testing.T) {
		got := choiceValues(cardTypeChoices("WEISS"))
		if !slices.Equal(got, []string{"weiss"}) {
			t.Errorf("got %v, want [weiss]", got)
		}
	})

	t.Run("no match gives no choices", func(t *testing.T) {
		if got := cardTypeChoices("jaune"); len(got) != 0 {
			t.Errorf("got %d choices, want 0", len(got))
		}
	})

	t.Run("results are ordered by id", func(t *testing.T) {
		ids := choiceValues(cardTypeChoices(""))
		if !slices.IsSorted(ids) {
			t.Errorf("choices are not sorted: %v", ids)
		}
	})

	t.Run("at most 25 choices", func(t *testing.T) {
		many := make(map[string]*cards.Card, 30)
		for i := range 30 {
			id := string(rune('a' + i))
			many[id] = &cards.Card{ID: id, Name: "Card " + id}
		}
		cards.Cards = many

		if got := cardTypeChoices(""); len(got) != 25 {
			t.Errorf("got %d choices, want 25", len(got))
		}
	})
}
