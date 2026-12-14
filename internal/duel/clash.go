package duel

import (
	"slices"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// ClashRules is the rock-paper-scissors between the attack types of two
// fighters in a duel. The types are data: any key of Beats is one.
type ClashRules struct {
	Beats       map[string][]string // type -> the types it beats
	BonusPct    int                 // damage bonus of the winner of a clash, in percent
	FirstStrike bool                // the winner of a clash acts first
}

// ClashType is the clash type of an attack: the declared one, none for an
// attack without power, else its arena kind.
func ClashType(a *cards.Attack) string {
	if a.Clash != "" {
		return a.Clash
	}
	if a.Power == 0 {
		return cards.ClashNone
	}
	return string(cards.AttackKind(a))
}

// Winner tells which of two clash types wins: 0 when a beats b, 1 when b
// beats a, -1 when neither does (none, equal types or no row).
func (r ClashRules) Winner(a, b string) int {
	switch {
	case a == cards.ClashNone || b == cards.ClashNone:
		return -1
	case slices.Contains(r.Beats[a], b):
		return 0
	case slices.Contains(r.Beats[b], a):
		return 1
	}
	return -1
}

// Types lists the clash types the rules know, sorted.
func (r ClashRules) Types() []string {
	ts := make([]string, 0, len(r.Beats))
	for t := range r.Beats {
		ts = append(ts, t)
	}
	sort.Strings(ts)
	return ts
}
