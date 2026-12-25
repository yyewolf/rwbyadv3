package loottables

import (
	"fmt"
	"math/rand"
)

// Amountable is loot that carries an amount, such as a sum of money.
// Items with an amount range set it on every value they draw.
type Amountable interface {
	SetAmount(amount int)
	GetAmount() int
}

// Item is an entry that draws one value, made fresh by its constructor.
// A nil constructor makes a nothing entry: it takes a draw and yields no
// loot, which is how a table says "most draws find nothing".
type Item[T any] struct {
	make func(r *rand.Rand) T

	weight  float64
	unique  bool
	always  bool
	enabled bool

	// The amount range. Min and max both zero means the value keeps the
	// amount its constructor gave it. The amount is drawn from dist when
	// set, else uniformly over the range in steps of step, and is clamped
	// to the range either way.
	min, max, step int
	dist           func(r *rand.Rand) int
}

// NewItem makes an item of the given weight drawing values from make.
func NewItem[T any](weight float64, make func(r *rand.Rand) T) *Item[T] {
	return &Item[T]{make: make, weight: weight, enabled: true}
}

// Nothing makes an entry of the given weight that yields no loot.
func Nothing[T any](weight float64) *Item[T] {
	return &Item[T]{weight: weight, enabled: true}
}

// WithAmountRange gives every drawn value an amount in [min, max], picked
// uniformly in steps of step. The item's values must be Amountable.
func (it *Item[T]) WithAmountRange(min, max, step int) *Item[T] {
	it.min, it.max, it.step = min, max, step
	return it
}

// WithDistribution draws the amount from dist instead of uniformly; it is
// still clamped to the amount range.
func (it *Item[T]) WithDistribution(dist func(r *rand.Rand) int) *Item[T] {
	it.dist = dist
	return it
}

// AlwaysDrop makes the item drop before any weighted draw.
func (it *Item[T]) AlwaysDrop() *Item[T] {
	it.always = true
	return it
}

// OnlyDropOnce makes the item drop at most once per ChooseRandomItems.
func (it *Item[T]) OnlyDropOnce() *Item[T] {
	it.unique = true
	return it
}

func (it *Item[T]) Draw(r *rand.Rand) []T {
	if it.make == nil {
		return nil
	}
	v := it.make(r)
	if it.min == 0 && it.max == 0 {
		return []T{v}
	}

	a, ok := any(v).(Amountable)
	if !ok {
		panic(fmt.Sprintf("loottables: %T has an amount range but is not Amountable", v))
	}
	if it.dist != nil {
		a.SetAmount(it.dist(r))
	} else {
		steps := (it.max-it.min)/it.step + 1
		a.SetAmount(it.min + r.Intn(steps)*it.step)
	}
	a.SetAmount(min(max(a.GetAmount(), it.min), it.max))
	return []T{v}
}

func (it *Item[T]) GetWeight() float64       { return it.weight }
func (it *Item[T]) SetWeight(weight float64) { it.weight = weight }
func (it *Item[T]) GetUnique() bool          { return it.unique }
func (it *Item[T]) GetAlways() bool          { return it.always }
func (it *Item[T]) GetEnabled() bool         { return it.enabled }
func (it *Item[T]) SetEnabled(enabled bool)  { it.enabled = enabled }

func (it *Item[T]) Copy() Entry[T] {
	c := *it
	return &c
}
