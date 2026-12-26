package lootbox

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dice"
)

// family is one base card with the members eligible for this pick.
type family struct {
	base    *cards.Card
	members []*cards.Card
}

// Pick draws one card in two steps: a family (a base card and its
// variants) weighted by the base card's effective scarcity, then a
// member of that family weighted by the member's own. It rolls pickTable
// from the shared dice, so dice.Seed replays it exactly.
//
// A set id restricts step 2 to members carrying that set in their
// categories, in season or not — including seasonal variants, which is
// part of what makes a set box worth having. A set no card carries, or
// a set renamed away, falls back to an any-card pick.
//
// A tier pick (setID == "") only sees base cards and variants whose
// season is running at now.
func Pick(cs map[string]*cards.Card, setID string, now time.Time) *cards.Card {
	table := pickTable(cs, setID, now)
	if table == nil && setID != "" {
		table = pickTable(cs, "", now)
	}
	if table == nil {
		return nil
	}
	return lootkit.Roll(dice.Source(), table)[0].Item
}

// pickTable is the two step pick as a lootkit table, nil when no card is
// eligible.
func pickTable(cs map[string]*cards.Card, setID string, now time.Time) lootkit.Entry[*cards.Card] {
	byBase := make(map[string]*family, len(cs))
	families := make([]*family, 0, len(cs))

	for _, c := range cs {
		if !eligible(c, setID, now) {
			continue
		}
		base := c.Base()
		f, ok := byBase[base.ID]
		if !ok {
			f = &family{base: base}
			byBase[base.ID] = f
			families = append(families, f)
		}
		f.members = append(f.members, c)
	}

	if len(families) == 0 {
		return nil
	}

	// Sorted, never in map order, so seeded replays are deterministic.
	sort.Slice(families, func(i, j int) bool {
		return families[i].base.ID < families[j].base.ID
	})
	for _, f := range families {
		slices.SortFunc(f.members, func(a, b *cards.Card) int {
			return strings.Compare(a.ID, b.ID)
		})
	}

	weight := func(c *cards.Card) float64 { return float64(Weight(EffectiveScarcity(c, now))) }
	return lootkit.OneOfBy(families,
		func(f *family) float64 { return weight(f.base) },
		func(f *family) lootkit.Entry[*cards.Card] {
			return lootkit.OneOfBy(f.members, weight, lootkit.Item[*cards.Card])
		},
	)
}

// eligible says whether a card may come out of this pick: for a tier
// pick the base card itself or a variant whose season is running; for a
// set pick any member carrying the set, season ignored. A card marked
// lootable: false never comes out of either pick; a card box granted
// for it does not go through here.
func eligible(c *cards.Card, setID string, now time.Time) bool {
	if !c.IsLootable() {
		return false
	}
	if setID == "" {
		return c.Parent == nil || InSeason(c.SeasonKind(), now)
	}
	return slices.Contains(c.Categories, setID)
}
