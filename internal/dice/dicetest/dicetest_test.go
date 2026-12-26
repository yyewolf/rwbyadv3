package dicetest

import (
	"testing"

	"github.com/yyewolf/lootkit"
)

func TestAt(t *testing.T) {
	half := lootkit.Chance(0.5, lootkit.Item(1))
	if got := lootkit.Roll(At(0.49), half); len(got) != 1 {
		t.Errorf("Chance(0.5) at 0.49 dropped %v, want a hit", got)
	}
	if got := lootkit.Roll(At(0.5), half); got != nil {
		t.Errorf("Chance(0.5) at 0.5 dropped %v, want a miss", got)
	}

	src := At(0.25, 0.75)
	u := lootkit.Uniform(0, 99)
	if a, b, c := u.Int(src), u.Int(src), u.Int(src); a != 25 || b != 75 || c != 25 {
		t.Errorf("At(0.25, 0.75) drew %d %d %d, want 25 75 25", a, b, c)
	}

	if got := lootkit.Uniform(54, 1412).Int(At(Top)); got != 1412 {
		t.Errorf("Uniform(54, 1412) at Top = %d, want 1412", got)
	}
}
