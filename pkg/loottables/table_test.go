package loottables

import (
	"math/rand"
	"testing"
)

// coins is a stand-in loot with an amount.
type coins struct{ n int }

func (c *coins) SetAmount(n int) { c.n = n }
func (c *coins) GetAmount() int  { return c.n }

func newCoins(*rand.Rand) *coins { return &coins{} }

type gem struct{}

func TestDrawsTheAskedAmount(t *testing.T) {
	table := New[*coins](NewItem(2, newCoins).WithAmountRange(30, 150, 1))
	out := table.ChooseRandomItems(rand.New(rand.NewSource(1)), 2)
	if len(out) != 2 {
		t.Fatalf("got %d items, want 2", len(out))
	}
	for _, c := range out {
		if c.n < 30 || c.n > 150 {
			t.Errorf("amount %d outside [30, 150]", c.n)
		}
	}
}

func TestStepAndClamp(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	stepped := New[*coins](NewItem(1, newCoins).WithAmountRange(10, 50, 10))
	clamped := New[*coins](NewItem(1, newCoins).WithAmountRange(10, 20, 1).
		WithDistribution(func(*rand.Rand) int { return 99 }))
	for range 200 {
		if n := stepped.ChooseRandomItems(r, 1)[0].n; n%10 != 0 || n < 10 || n > 50 {
			t.Fatalf("stepped amount %d", n)
		}
		if n := clamped.ChooseRandomItems(r, 1)[0].n; n != 20 {
			t.Fatalf("clamped amount %d, want 20", n)
		}
	}
}

func TestNothingTakesADrawButYieldsNoLoot(t *testing.T) {
	table := New(Nothing[gem](1).AlwaysDrop().OnlyDropOnce(), Nothing[gem](5))
	if out := table.ChooseRandomItems(rand.New(rand.NewSource(3)), 4); len(out) != 0 {
		t.Fatalf("got %d items from nothing entries", len(out))
	}
}

func TestOnlyDropOnce(t *testing.T) {
	table := New(
		NewItem(100, func(*rand.Rand) gem { return gem{} }).OnlyDropOnce(),
		Nothing[gem](1),
	)
	r := rand.New(rand.NewSource(4))
	for range 500 {
		if out := table.ChooseRandomItems(r, 5); len(out) > 1 {
			t.Fatalf("unique item dropped %d times", len(out))
		}
	}
}

func TestSubTableDrawsItsCount(t *testing.T) {
	gems := func(*rand.Rand) gem { return gem{} }
	table := New[gem](NewSubLootTable(1, NewItem(10, gems)).Drop(3).AlwaysDrop().OnlyDropOnce())
	if out := table.ChooseRandomItems(rand.New(rand.NewSource(5)), 1); len(out) != 3 {
		t.Fatalf("got %d items, want the sub table's 3", len(out))
	}
}

// The sub table's own weight, not its entries', decides how often it is
// picked against its siblings.
func TestSubTableWeight(t *testing.T) {
	gems := func(*rand.Rand) gem { return gem{} }
	table := New(NewSubLootTable(1, NewItem(1000, gems)), Nothing[gem](3))
	r := rand.New(rand.NewSource(6))
	const n = 20_000
	hits := 0
	for range n {
		hits += len(table.ChooseRandomItems(r, 1))
	}
	if got := float64(hits) / n; got < 0.23 || got > 0.27 {
		t.Fatalf("sub table picked %.3f of draws, want about 0.25", got)
	}
}

// A table is reusable: draws mutate a copy, never the table itself.
func TestTableIsReusable(t *testing.T) {
	item := NewItem(1, func(*rand.Rand) gem { return gem{} }).OnlyDropOnce()
	table := New[gem](item)
	r := rand.New(rand.NewSource(7))
	for range 3 {
		if out := table.ChooseRandomItems(r, 1); len(out) != 1 {
			t.Fatalf("got %d items, want 1", len(out))
		}
	}
	if !item.GetEnabled() || item.GetWeight() != 1 {
		t.Fatalf("draws mutated the table's entry")
	}
}

func TestAmountRangeNeedsAmountable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for an amount range on a non Amountable item")
		}
	}()
	New[gem](NewItem(1, func(*rand.Rand) gem { return gem{} }).WithAmountRange(1, 2, 1)).
		ChooseRandomItems(rand.New(rand.NewSource(8)), 1)
}
