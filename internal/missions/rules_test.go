package missions

import (
	"fmt"
	"testing"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dice"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins missions and hunts: durations, which cards go where,
// and what they pay over seeded rolls.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Expeditions")
	b.Rule("mission duration", missionDuration)
	b.Rule("hunt duration", huntDuration)
	b.Rule("card XP multiplier (card.GetXPReward)", missionCardXPMultiplier)
	grimm := &cards.Card{Type: cards.CardTypeGrimm}
	char := &cards.Card{Type: cards.CardTypeCharacter}
	for _, k := range []models.ExpeditionKind{models.ExpeditionMission, models.ExpeditionHunt} {
		b.Rule(fmt.Sprintf("%s takes character/grimm/untyped/unknown", k),
			fmt.Sprint(CardAllowed(k, char), CardAllowed(k, grimm), CardAllowed(k, &cards.Card{}), CardAllowed(k, nil)))
		b.Rule(fmt.Sprintf("%s flavors", k), len(Flavors(k)))
	}

	b.Section("Rewards over 20000 seeded rolls with 100 card XP: fail%, xp, liens min/mean/max, classic%, rare%")
	const n = 20_000
	for _, k := range []models.ExpeditionKind{models.ExpeditionMission, models.ExpeditionHunt} {
		for _, lvl := range []int64{1, 10, 50} {
			for _, left := range []int64{5, 1, 0} {
				dice.Seed(1)
				rng := dice.Source()
				var failed, classic, rare, dropped int
				var xps = map[int64]bool{}
				lo, hi, sum, paid := int64(1<<62), int64(0), int64(0), 0
				for range n {
					r := rollRewards(rng, k, 100, lvl, left)
					xps[r.CardXP] = true
					if r.Failed {
						failed++
						if r.Liens != 0 || r.ClassicBoxes+r.RareBoxes != 0 {
							t.Fatal("a failed hunt paid more than XP")
						}
						continue
					}
					paid++
					lo, hi, sum = min(lo, r.Liens), max(hi, r.Liens), sum+r.Liens
					classic += r.ClassicBoxes
					rare += r.RareBoxes
					if r.BoxesDropped {
						dropped++
					}
				}
				xpList := []int64{}
				for _, x := range []int64{50, 100, 150, 300} {
					if xps[x] {
						xpList = append(xpList, x)
					}
				}
				b.Linef("%s level %d room %d: %.1f%% xp%v liens %d/%d/%d classic %.1f%% rare %.1f%% dropped %d",
					k, lvl, left, float64(failed)*100/n, xpList, lo, sum/int64(max(paid, 1)), hi,
					float64(classic)*100/n, float64(rare)*100/n, dropped)
			}
		}
	}

	b.Section("Mission liens bounds by card level (the level bonus stops at liensLevelCap)")
	for _, lvl := range []int64{1, 50, 100, 101, 250, 500} {
		dice.Seed(1)
		rng := dice.Source()
		lo, hi := int64(1<<62), int64(0)
		for range 5_000 {
			r := rollRewards(rng, models.ExpeditionMission, 100, lvl, 5)
			lo, hi = min(lo, r.Liens), max(hi, r.Liens)
		}
		b.Linef("level %d: %d..%d", lvl, lo, hi)
	}

	b.Section("Expedition tables at card level 10")
	b.Lines(lootkit.Explain(expeditionTable(models.ExpeditionMission, 10)))
	b.Lines(lootkit.Explain(expeditionTable(models.ExpeditionHunt, 10)))
	rulebook.Check(t, "rules", b)
}
