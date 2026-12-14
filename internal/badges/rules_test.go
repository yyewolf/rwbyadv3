package badges

import (
	"slices"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the badge registry — one line per badge, its kind, name
// and set — and, over the real card library, the families each team set
// requires.
func TestRulebook(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}

	b := rulebook.New()

	b.Section("Registry")
	b.Rule("count", len(All()))
	for _, badge := range All() {
		b.Linef("%s kind=%s name=%q set=%s", badge.ID, badge.Kind, badge.Name, badge.Set)
	}

	b.Section("Team sets: the families (base cards) each requires")
	for _, badge := range All() {
		if badge.Kind != KindEarned {
			continue
		}
		b.Linef("%s requires %v", badge.Set, setFamilies(cs, badge.Set))
	}

	rulebook.Check(t, "rules", b)
}

// TestGet: the registry resolves its own ids and refuses others.
func TestGet(t *testing.T) {
	if _, ok := Get("team-rwby"); !ok {
		t.Fatal("team-rwby is not in the registry")
	}
	if b, ok := Get("veteran"); !ok || b.Kind != KindGranted {
		t.Fatalf("veteran = %+v, ok %v; want a granted badge", b, ok)
	}
	if _, ok := Get("gone"); ok {
		t.Fatal("an unknown id resolved")
	}
}

// TestCountEarnedKind: granted badges show but never count toward the
// earned total, which is the registry's earned size.
func TestCountEarnedKind(t *testing.T) {
	total := 0
	for _, b := range All() {
		if b.Kind == KindEarned {
			total++
		}
	}

	none := []Earned{}
	if earned, want := CountEarnedKind(none); earned != 0 || want != total {
		t.Fatalf("empty list: (%d, %d), want (0, %d)", earned, want, total)
	}

	list := []Earned{
		{Badge: Badge{ID: "veteran", Kind: KindGranted}},
		{Badge: Badge{ID: "team-rwby", Kind: KindEarned}},
		{Badge: Badge{ID: "team-jnpr", Kind: KindEarned}},
	}
	if earned, want := CountEarnedKind(list); earned != 2 || want != total {
		t.Fatalf("(%d, %d), want (2, %d)", earned, want, total)
	}
}

// TestCompletedSets: a set is complete when the player owns a card of every
// family that carries it — any variant covers its base's family, and a
// family whose only member with the set is a variant still counts once,
// through its base card.
func TestCompletedSets(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}

	// Three of the four RWBY families: not complete yet.
	three := []string{"ruby", "weiss-schnee", "yang-xiao-long"}
	if slices.Contains(CompletedSets(three, cs), "Team RWBY") {
		t.Fatal("three families completed Team RWBY")
	}

	// The fourth completes it.
	if got := CompletedSets(append(slices.Clone(three), "blake-belladonna"), cs); !slices.Contains(got, "Team RWBY") {
		t.Fatalf("all four families: %v, want Team RWBY", got)
	}

	// Ruby's seasonal variant covers the ruby family on its own.
	summer := []string{"ruby/summer", "weiss-schnee", "blake-belladonna", "yang-xiao-long"}
	if got := CompletedSets(summer, cs); !slices.Contains(got, "Team RWBY") {
		t.Fatalf("ruby/summer instead of ruby: %v, want Team RWBY", got)
	}

	// Unknown card ids are ignored, and an empty hand completes nothing.
	if got := CompletedSets([]string{"gone"}, cs); len(got) != 0 {
		t.Fatalf("unknown id: %v, want none", got)
	}
	if got := CompletedSets(nil, cs); len(got) != 0 {
		t.Fatalf("empty hand: %v, want none", got)
	}

	// A family whose only card carrying the set is a variant still counts
	// once, through its base card.
	ruby := &cards.Card{ID: "ruby", Name: "Ruby", Categories: []string{"Starter"}}
	summerOnly := &cards.Card{ID: "ruby/summer", Name: "Summer", Categories: []string{"Solo Set", "Summer"}, Parent: ruby}
	partner := &cards.Card{ID: "partner", Name: "Partner", Categories: []string{"Solo Set"}}
	solo := map[string]*cards.Card{"ruby": ruby, "ruby/summer": summerOnly, "partner": partner}

	if got := CompletedSets([]string{"ruby/summer", "partner"}, solo); !slices.Contains(got, "Solo Set") {
		t.Fatalf("variant-only family: %v, want Solo Set", got)
	}
	// Owning any card of that family covers it: the family, not the card's
	// own categories, is what the set requires.
	if got := CompletedSets([]string{"ruby", "partner"}, solo); !slices.Contains(got, "Solo Set") {
		t.Fatalf("base of a variant-only family: %v, want Solo Set", got)
	}
}
