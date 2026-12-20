package lootbox

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// TestSets counts only lootable members: a family whose every member is
// unlootable does not make a set grantable, so a set box can never
// promise a family the pick would skip.
func TestSets(t *testing.T) {
	no := false
	unlootable := &cards.Card{ID: "u", Name: "U", Categories: []string{"S"}, Lootable: &no}
	lootable := &cards.Card{ID: "l", Name: "L", Categories: []string{"S", "T"}}

	got := Sets(map[string]*cards.Card{"u": unlootable, "l": lootable})
	if got["S"] != 1 {
		t.Fatalf("Sets[S] = %d, want 1 (the unlootable family does not count)", got["S"])
	}
	if got["T"] != 1 {
		t.Fatalf("Sets[T] = %d, want 1", got["T"])
	}
}
