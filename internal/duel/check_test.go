package duel

import (
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// plainAttacks is 4 power-0 attacks, the shape of a card that cannot hurt
// anyone on its own.
func plainAttacks() []cards.Attack {
	return []cards.Attack{
		{ID: "a", Name: "A", Power: 0, Speed: 0},
		{ID: "b", Name: "B", Power: 0, Speed: 0},
		{ID: "c", Name: "C", Power: 0, Speed: 0},
		{ID: "d", Name: "D", Power: 0, Speed: 0},
	}
}

func TestCheckPassesValidCards(t *testing.T) {
	cs := loadTestCards(t)
	adam, ok := cs["adam"]
	if !ok {
		t.Fatal("no testdata card adam")
	}
	base := &cards.Card{
		ID:        "base",
		Name:      "Base",
		BaseStats: mkStats(180, 82, 23, 50, 0, 5),
		Attacks:   plainAttacks(),
	}
	if err := Check(map[string]*cards.Card{"adam": adam, "base": base}, scriptRules()); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestCheckYAMLSemblance(t *testing.T) {
	card := &cards.Card{
		ID:        "yamlsemb",
		Name:      "YAML Semblance",
		BaseStats: mkStats(300, 100, 0, 10, 0, 0),
		Attacks:   plainAttacks(),
		Semblance: &cards.Semblance{Name: "Burst", AuraCost: 20, Power: 60},
	}
	if err := Check(map[string]*cards.Card{"yamlsemb": card}, scriptRules()); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestCheckCatchesRuntimeStateBug(t *testing.T) {
	card := &cards.Card{
		ID:        "stately",
		Name:      "Stately",
		BaseStats: mkStats(300, 100, 0, 10, 0, 0),
		Attacks:   plainAttacks(),
		// Reading an undeclared state field passes NewLibrary and only
		// fails when the hook runs.
		ScriptSource: "def on_damaged(ctx, hit):\n    ctx.state.undeclared += 1\n",
	}
	cs := map[string]*cards.Card{"stately": card}
	if _, err := NewLibrary(cs, scriptRules()); err != nil {
		t.Fatalf("NewLibrary should pass: %v", err)
	}
	err := Check(cs, scriptRules())
	if err == nil {
		t.Fatal("Check should catch the undeclared state read")
	}
	if !strings.Contains(err.Error(), "stately") {
		t.Fatalf("error %q does not name the card", err)
	}
	if strings.Contains(err.Error(), "card stately: card stately") {
		t.Fatalf("error %q names the card twice", err)
	}
}

func TestCheckRealCards(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("cards.LoadCards: %v", err)
	}
	// The bot checks the shipped cards against the default rules at start;
	// the test rules know no clash types, so declared clash overrides
	// would fail here while passing in production.
	if err := Check(cs, DefaultRules()); err != nil {
		t.Fatalf("Check: %v", err)
	}
}
