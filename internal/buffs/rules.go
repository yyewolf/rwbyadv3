// Package buffs holds the card buff rules: how many buffs a card can
// carry, what the next one costs in Dust, and one transactional Apply that
// both the /buff command and the Activity forge call, so the two entry
// points can never disagree about what a buff did.
//
// The pure rules live here in rules.go; apply.go runs the change over the
// database.
package buffs

// MaxBuffs is how many buffs a card can carry. Each buff is permanent,
// travels with the card and can never be removed or refunded.
const MaxBuffs = 3

// Costs is the price in Dust of the next buff on a card at n buffs: the
// first buff costs Costs[0], and so on. Maxing a card costs 19 Dust.
var Costs = [MaxBuffs]int64{3, 6, 10}

// Cost returns the price in Dust of buffing a card at buffs buffs: ok is
// false when the card is at the cap or the count is nonsensical, and then
// no buff can be bought at any price.
func Cost(buffs int) (price int64, ok bool) {
	if buffs < 0 || buffs >= MaxBuffs {
		return 0, false
	}
	return Costs[buffs], true
}
