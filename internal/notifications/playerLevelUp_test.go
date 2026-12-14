package notifications

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

var testNow = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

func TestRollRewardsSpecialBoxes(t *testing.T) {
	previousCards := cards.Cards
	cards.Cards = map[string]*cards.Card{
		"ruby":   {ID: "ruby"},
		"weiss":  {ID: "weiss"},
		"blake":  {ID: "blake"},
		"yang":   {ID: "yang"},
		"grimm1": {ID: "grimm1"},
	}
	defer func() { cards.Cards = previousCards }()

	tests := []struct {
		name        string
		level       int64
		levelBefore int64
		wantBoxes   int
	}{
		{name: "no milestone yet", level: 24, levelBefore: 1, wantBoxes: 0},
		{name: "reaching 25 grants one", level: 25, levelBefore: 24, wantBoxes: 1},
		{name: "two milestones over a jump", level: 50, levelBefore: 24, wantBoxes: 2},
		{name: "milestone inside a multi-level gain", level: 30, levelBefore: 20, wantBoxes: 1},
		{name: "the next milestone is 50", level: 49, levelBefore: 25, wantBoxes: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rewards := rollRewards(tt.level, tt.levelBefore, testNow)

			if len(rewards.SpecialBoxes) != tt.wantBoxes {
				t.Errorf("rollRewards(%d, %d): got %d special box(es), want %d",
					tt.level, tt.levelBefore, len(rewards.SpecialBoxes), tt.wantBoxes)
			}

			for _, id := range rewards.SpecialBoxes {
				if _, ok := cards.Cards[id]; !ok {
					t.Errorf("rollRewards(%d, %d): special box card type %q is not a loaded card",
						tt.level, tt.levelBefore, id)
				}
			}
		})
	}
}

func TestRollRewardsSpecialBoxWithoutCards(t *testing.T) {
	previousCards := cards.Cards
	cards.Cards = nil
	defer func() { cards.Cards = previousCards }()

	rewards := rollRewards(25, 24, testNow)
	if len(rewards.SpecialBoxes) != 0 {
		t.Errorf("rollRewards with no loaded cards: got %d special box(es), want 0",
			len(rewards.SpecialBoxes))
	}
}
