package notifications

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// now pins the weighted pick's date: the test cards have no release date
// and no variants, so the rewards do not depend on it.
var now = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// TestEveryTenLevelsPaysDust pins the guaranteed dust crystal: reaching
// every tenth level always pays one, on top of which the 17.5% roll can
// grant one more. Seed 2987 is probed so that no chance roll passes with
// it, which leaves the guaranteed crystal as the only possible source of
// dust and keeps the expected amounts exact.
func TestEveryTenLevelsPaysDust(t *testing.T) {
	previous := cards.Cards
	cards.Cards = map[string]*cards.Card{"ruby": {ID: "ruby"}}
	defer func() { cards.Cards = previous }()

	tests := []struct {
		name        string
		level       int64
		levelBefore int64
		wantDust    int
	}{
		// The every-ten branch fires when the gained level is one below a
		// multiple of ten, so reaching 19 pays a crystal and reaching 20
		// does not.
		{name: "reaching 19 crosses", level: 19, levelBefore: 18, wantDust: 1},
		{name: "reaching 20 does not cross", level: 20, levelBefore: 19, wantDust: 0},
		// A jump from 0 to 30 crosses three tenths, one crystal each.
		{name: "three crossings over a jump", level: 30, levelBefore: 0, wantDust: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stats.Seed(2987)
			rewards := rollRewards(tt.level, tt.levelBefore, now)
			if rewards.Dust != tt.wantDust {
				t.Errorf("rollRewards(%d, %d): got %d dust crystal(s), want %d",
					tt.level, tt.levelBefore, rewards.Dust, tt.wantDust)
			}
		})
	}
}

// TestRulebook pins the player level-up rewards: the Liens' bounds per
// level, and over seeded level-ups how often boxes, rare boxes, dust,
// backpacks and special boxes come.
func TestRulebook(t *testing.T) {
	previous := cards.Cards
	cards.Cards = map[string]*cards.Card{"ruby": {ID: "ruby"}}
	defer func() { cards.Cards = previous }()

	b := rulebook.New()
	b.Section("Liens for reaching a level (min..max)")
	defer func(i func(int) int, i63 func(int64) int64) { rollIntn, rollInt63n = i, i63 }(rollIntn, rollInt63n)
	for _, lvl := range []int64{2, 5, 10, 25, 50, 100, 200} {
		rollInt63n = func(int64) int64 { return 0 }
		lo := rollRewards(lvl, lvl-1, now).Liens
		rollInt63n = func(n int64) int64 { return n - 1 }
		hi := rollRewards(lvl, lvl-1, now).Liens
		b.Rule(fmt.Sprint("level ", lvl), fmt.Sprintf("%d..%d", lo, hi))
	}
	rollIntn, rollInt63n = func(n int) int { return n - 1 }, func(int64) int64 { return 0 }

	b.Section("Dust for reaching a level")
	b.Rule("every 10 levels", "1 Dust guaranteed, plus the existing 17.5% chance of one more")

	b.Section("Per single level-up over 10000 seeded ones: boxes, rare boxes, dust, backpacks, special boxes (totals)")
	for _, lvl := range []int64{9, 10, 11, 20, 25, 50, 100} {
		stats.Seed(1)
		var sum PlayerLevelUpRewards
		var special int
		for range 10_000 {
			r := rollRewards(lvl, lvl-1, now)
			sum.Boxes += r.Boxes
			sum.RareBoxes += r.RareBoxes
			sum.Dust += r.Dust
			sum.Backpacks += r.Backpacks
			special += len(r.SpecialBoxes)
		}
		b.Rule(fmt.Sprint("reaching level ", lvl), fmt.Sprint(sum.Boxes, " ", sum.RareBoxes, " ", sum.Dust, " ", sum.Backpacks, " ", special))
	}
	rulebook.Check(t, "rules", b)
}
