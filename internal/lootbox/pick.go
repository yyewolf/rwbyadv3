package lootbox

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// family is one base card with the members eligible for this pick.
type family struct {
	base    *cards.Card
	members []*cards.Card
}

// Pick draws one card in two steps: a family (a base card and its
// variants) weighted by the base card's effective scarcity, then a
// member of that family weighted by the member's own. Every draw walks
// cumulative weights from stats.RandN, so stats.Seed replays it exactly.
//
// A set id restricts step 2 to members carrying that set in their
// categories, in season or not — including seasonal variants, which is
// part of what makes a set box worth having. A set no card carries, or
// a set renamed away, falls back to an any-card pick.
//
// A tier pick (setID == "") only sees base cards and variants whose
// season is running at now.
func Pick(cs map[string]*cards.Card, setID string, now time.Time) *cards.Card {
	card := pick(cs, setID, now)
	if card == nil && setID != "" {
		card = pick(cs, "", now)
	}
	return card
}

func pick(cs map[string]*cards.Card, setID string, now time.Time) *cards.Card {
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

	f := weightedPick(families, func(f *family) int {
		return Weight(EffectiveScarcity(f.base, now))
	})

	slices.SortFunc(f.members, func(a, b *cards.Card) int {
		return strings.Compare(a.ID, b.ID)
	})

	return weightedPick(f.members, func(c *cards.Card) int {
		return Weight(EffectiveScarcity(c, now))
	})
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

// weightedPick draws one entry by cumulative weight: n lands somewhere
// in [0, total), and the entry whose weight covers n wins.
func weightedPick[T any](items []T, weight func(T) int) T {
	total := 0
	for _, item := range items {
		total += weight(item)
	}

	n := stats.RandN(0, total)
	for _, item := range items {
		n -= weight(item)
		if n < 0 {
			return item
		}
	}

	// RandN never returns total, and every weight is positive; this is
	// only here for the compiler.
	return items[len(items)-1]
}
