package badges

import (
	"slices"
	"strings"
	"testing"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// giveCardType seeds the card_types row a card of this library card needs,
// as giveCard's inserts reference it.
func giveCardType(t *testing.T, db *models.DB, c *cards.Card) {
	t.Helper()

	row := &models.CardType{
		ID:          c.ID,
		Name:        c.Name,
		SCategories: strings.ToLower(strings.Join(c.Categories, ";")),
	}
	if _, err := db.CardTypes.Upsert(t.Context(), row, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
}

// TestBackfill: a player who completed a team before badges existed gets
// its badge on the backfill run, and a second run awards nothing more.
func TestBackfill(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	if (BackfillArgs{}).Kind() != "badges_backfill" {
		t.Fatalf("job kind = %q, want badges_backfill", (BackfillArgs{}).Kind())
	}

	// The library gains a two-family Team JNPR: the player under test
	// collects it while the RWBY players of the other tests stay whole.
	cs := collectTestCards()
	jaune := &cards.Card{ID: "jaune-arc", Name: "Jaune Arc", Categories: []string{"Team JNPR"}}
	nora := &cards.Card{ID: "nora", Name: "Nora Valkyrie", Categories: []string{"Team JNPR"}}
	cs[jaune.ID] = jaune
	cs[nora.ID] = nora

	playerID := "badge-backfill"
	giveCardType(t, db, jaune)
	giveCardType(t, db, nora)
	badgeTestPlayer(t, db, playerID)
	giveCard(t, db, playerID, jaune.ID)
	giveCard(t, db, playerID, nora.ID)

	awarded, err := Backfill(ctx, db, cs, badgeNow)
	if err != nil {
		t.Fatal(err)
	}
	if awarded != 1 {
		t.Fatalf("backfill awarded %d badges, want 1", awarded)
	}

	held, err := ForPlayer(ctx, db, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(held, func(e Earned) bool { return e.ID == "team-jnpr" }) {
		t.Fatalf("after the backfill: %v, want team-jnpr held", held)
	}

	// A second run is a no-op: the badge is already there.
	again, err := Backfill(ctx, db, cs, badgeNow.Add(1_000_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if again != 0 {
		t.Fatalf("second backfill awarded %d badges, want 0", again)
	}
}
