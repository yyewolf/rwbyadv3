// Package loottables draws weighted loot. A table lists entries: items,
// which draw one value, sub tables, which draw several from their own
// entries, and nothing entries, which draw no value but still use up a
// draw. Entries can always drop, drop only once, or both.
//
// The package knows nothing about the game: a table is typed by the loot
// it yields, and all randomness comes from the caller's *rand.Rand, so a
// seeded source gives the same draws every time.
package loottables

import "math/rand"

// Entry is one line of a loot table. Draws mutate an entry (its weight
// and whether it may drop again), so a table copies its entries before
// every draw and stays reusable.
type Entry[T any] interface {
	GetWeight() float64
	SetWeight(weight float64)
	// Draw returns the loot for one draw: one value for an item, several
	// for a sub table, none for a nothing entry.
	Draw(r *rand.Rand) []T
	GetUnique() bool
	GetAlways() bool
	GetEnabled() bool
	SetEnabled(enabled bool)
	Copy() Entry[T]
}

// LootTable is a list of entries drawn from by weight.
type LootTable[T any] []Entry[T]

// New builds a loot table from its entries.
func New[T any](entries ...Entry[T]) LootTable[T] {
	return entries
}

// Copy returns a deep copy of the table, so draws can mutate it.
func (lt LootTable[T]) Copy() LootTable[T] {
	out := make(LootTable[T], 0, len(lt))
	for _, entry := range lt {
		out = append(out, entry.Copy())
	}
	return out
}

// ChooseRandomItems makes amount draws from the table and returns the loot
// they yield. Always drop entries are drawn first: once if they drop only
// once, else once per point of weight. The remaining draws pick enabled
// entries by weight, and every pick lowers the picked entry's weight by
// one. Drawing stops early when no weight is left.
func (lt LootTable[T]) ChooseRandomItems(r *rand.Rand, amount int) []T {
	lt = lt.Copy()

	var draws [][]T
	done := func() bool { return len(draws) >= amount }

	for _, entry := range lt {
		if !entry.GetAlways() {
			continue
		}
		if entry.GetUnique() {
			draws = append(draws, entry.Draw(r))
			entry.SetEnabled(false)
			if done() {
				return flatten(draws)
			}
			continue
		}
		for i := 0; i < int(entry.GetWeight()); i++ {
			draws = append(draws, entry.Draw(r))
			if done() {
				return flatten(draws)
			}
			entry.SetWeight(entry.GetWeight() - 1)
		}
	}

	for !done() {
		total := 0.0
		for _, entry := range lt {
			if entry.GetEnabled() {
				total += entry.GetWeight()
			}
		}
		if total == 0 {
			break
		}

		point := r.Float64() * total
		for _, entry := range lt {
			if !entry.GetEnabled() {
				continue
			}
			point -= entry.GetWeight()
			if point <= 0 {
				draws = append(draws, entry.Draw(r))
				if entry.GetUnique() {
					entry.SetEnabled(false)
				}
				entry.SetWeight(entry.GetWeight() - 1)
				break
			}
		}
	}
	return flatten(draws)
}

func flatten[T any](draws [][]T) []T {
	var out []T
	for _, d := range draws {
		out = append(out, d...)
	}
	return out
}
