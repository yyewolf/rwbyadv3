package notifications

import (
	"strings"
	"testing"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dice"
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
			rewards := rollRewards(dice.Source(), tt.level, tt.levelBefore, testNow)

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

	rewards := rollRewards(dice.Source(), 25, 24, testNow)
	if len(rewards.SpecialBoxes) != 0 {
		t.Errorf("rollRewards with no loaded cards: got %d special box(es), want 0",
			len(rewards.SpecialBoxes))
	}
}

// TestLevelOneAndZero rolls the smallest levels, where the box amount's
// range is a single value: neither may panic.
func TestLevelOneAndZero(t *testing.T) {
	previousCards := cards.Cards
	cards.Cards = map[string]*cards.Card{"ruby": {ID: "ruby"}}
	defer func() { cards.Cards = previousCards }()

	if r := rollRewards(dice.Source(), 1, 0, testNow); r.Liens < 54 {
		t.Errorf("reaching level 1 paid %d Liens, want at least 54", r.Liens)
	}
	levelTable(0, 0)
}

// TestBoxAmountsUseTheFinalLevel: every level gained in one jump rolls its
// box amounts up to the square root of the level reached, as before
// lootkit, while its Liens follow the level gained.
func TestBoxAmountsUseTheFinalLevel(t *testing.T) {
	got := lootkit.Explain(levelTable(1, 9))
	for _, want := range []string{"box × uniform(1, 3)", "rare box × uniform(1, 3)", "liens × uniform(54, 218)"} {
		if !strings.Contains(got, want) {
			t.Errorf("levelTable(1, 9) lacks %q:\n%s", want, got)
		}
	}
}
