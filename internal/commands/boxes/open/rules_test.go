package open

import (
	"fmt"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// TestRulebook pins what each box type yields over seeded openings of the
// real card library: the card types, the rarities, the IVs, and that a
// box granted for a card yields that card.
func TestRulebook(t *testing.T) {
	cs, err := cards.LoadCards("../../../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	b := rulebook.New()
	const n = 20_000
	b.Section(fmt.Sprintf("Openings over %d seeded boxes: characters/grimm, rarity common..collector, IV mean, IV range", n))
	for _, bt := range models.LootBoxTypes() {
		stats.Seed(1)
		box := boxOf(bt)
		var chars, grimm int
		var rarity [6]int
		ivSum, ivLo, ivHi := 0.0, math.Inf(1), math.Inf(-1)
		for range n {
			c := box.PickFrom(&models.LootBox{Type: bt}, cs)
			if cs[c.CardType].Type == cards.CardTypeGrimm {
				grimm++
			} else {
				chars++
			}
			rarity[c.Rarity]++
			ivSum += c.IndividualValue
			ivLo, ivHi = math.Min(ivLo, c.IndividualValue), math.Max(ivHi, c.IndividualValue)
			if c.Level != 1 || c.ExperiencePointsThreshold != c.GetNextLevelXP() || !c.Available {
				t.Fatalf("%s opened a card at level %d", bt, c.Level)
			}
		}
		r := ""
		for _, k := range rarity {
			r += fmt.Sprintf(" %.2f%%", float64(k)*100/n)
		}
		b.Rule(string(bt), fmt.Sprintf("%d/%d,%s, %.1f, %.1f..%.1f", chars, grimm, r, ivSum/n, ivLo, ivHi))
	}

	b.Section("Boxes granted for a card")
	for _, bt := range models.LootBoxTypes() {
		id := "ruby"
		c := boxOf(bt).PickFrom(&models.LootBox{Type: bt, CardTypeID: &id}, cs)
		gone := "vanished-card"
		d := boxOf(bt).PickFrom(&models.LootBox{Type: bt, CardTypeID: &gone}, cs)
		b.Rule(string(bt)+" for ruby yields ruby / a vanished card yields any", fmt.Sprint(c.CardType == id, d.CardType != gone))
	}
	rulebook.Check(t, "rules", b)
}
