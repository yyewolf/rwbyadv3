package veterans

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
)

func TestReleasedSet(t *testing.T) {
	cs := claimTestCards()
	hold := func(ids ...string) {
		held := false
		for _, id := range ids {
			cs[id].Lootable = &held
		}
	}

	if got := releasedSet("Team STRQ", cs); got != "Team STRQ" {
		t.Errorf("a set that is out became %q", got)
	}
	hold("qrow-branwen", "raven-branwen")
	if got := releasedSet("Team STRQ", cs); got != "Team RWBY" {
		t.Errorf("a held back set became %q, want Team RWBY", got)
	}
	hold("ruby", "weiss-schnee")
	if got := releasedSet("Team STRQ", cs); got != "Team JNPR" {
		t.Errorf("with Team RWBY held back too it became %q, want Team JNPR", got)
	}
	if got := releasedSet("", cs); got != "" {
		t.Errorf("a box for any card became %q", got)
	}
}

// TestShippedCardsCoverEveryVeteran holds the real card files to it: every
// set the import hands out must lead to a box that can be granted.
func TestShippedCardsCoverEveryVeteran(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range MainSets {
		if got := releasedSet(set, cs); lootbox.Sets(cs)[got] < 2 {
			t.Errorf("a %s veteran gets a %s box, which cannot be granted", set, got)
		}
	}
}
