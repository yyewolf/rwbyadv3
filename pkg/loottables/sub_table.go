package loottables

import "math/rand"

// SubLootTable is an entry holding its own table: one draw of it makes
// count draws from its entries.
type SubLootTable[T any] struct {
	table LootTable[T]

	weight  float64
	count   int
	unique  bool
	always  bool
	enabled bool
}

// NewSubLootTable makes a sub table of the given weight over entries. It
// makes one draw from them until Drop says otherwise.
func NewSubLootTable[T any](weight float64, entries ...Entry[T]) *SubLootTable[T] {
	return &SubLootTable[T]{table: entries, weight: weight, count: 1, enabled: true}
}

// Drop sets how many draws one draw of the sub table makes.
func (st *SubLootTable[T]) Drop(count int) *SubLootTable[T] {
	st.count = count
	return st
}

// AlwaysDrop makes the sub table drop before any weighted draw.
func (st *SubLootTable[T]) AlwaysDrop() *SubLootTable[T] {
	st.always = true
	return st
}

// OnlyDropOnce makes the sub table drop at most once per ChooseRandomItems.
func (st *SubLootTable[T]) OnlyDropOnce() *SubLootTable[T] {
	st.unique = true
	return st
}

func (st *SubLootTable[T]) Draw(r *rand.Rand) []T {
	return st.table.ChooseRandomItems(r, st.count)
}

func (st *SubLootTable[T]) GetWeight() float64       { return st.weight }
func (st *SubLootTable[T]) SetWeight(weight float64) { st.weight = weight }
func (st *SubLootTable[T]) GetUnique() bool          { return st.unique }
func (st *SubLootTable[T]) GetAlways() bool          { return st.always }
func (st *SubLootTable[T]) GetEnabled() bool         { return st.enabled }
func (st *SubLootTable[T]) SetEnabled(enabled bool)  { st.enabled = enabled }

func (st *SubLootTable[T]) Copy() Entry[T] {
	c := *st
	c.table = st.table.Copy()
	return &c
}
