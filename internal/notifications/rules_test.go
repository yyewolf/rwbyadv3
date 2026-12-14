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

// TestRulebook pins the player level-up rewards: the Liens' bounds per
// level, and over seeded level-ups how often boxes, rare boxes, gold
// stars, backpacks and special boxes come.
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

	b.Section("Per single level-up over 10000 seeded ones: boxes, rare boxes, gold stars, backpacks, special boxes (totals)")
	for _, lvl := range []int64{9, 10, 11, 20, 25, 50, 100} {
		stats.Seed(1)
		var sum PlayerLevelUpRewards
		var special int
		for range 10_000 {
			r := rollRewards(lvl, lvl-1, now)
			sum.Boxes += r.Boxes
			sum.RareBoxes += r.RareBoxes
			sum.GoldStars += r.GoldStars
			sum.Backpacks += r.Backpacks
			special += len(r.SpecialBoxes)
		}
		b.Rule(fmt.Sprint("reaching level ", lvl), fmt.Sprint(sum.Boxes, " ", sum.RareBoxes, " ", sum.GoldStars, " ", sum.Backpacks, " ", special))
	}
	rulebook.Check(t, "rules", b)
}
