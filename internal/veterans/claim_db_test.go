package veterans

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB opens the models over the disposable database TEST_DATABASE_URL
// points at, with the migrations applied.
func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	return db
}

// claimNow pins the clock the tests claim at.
var claimNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// claimTestCards is a hand-built library: each main set has two families,
// so a special set box can be granted for any of them.
func claimTestCards() map[string]*cards.Card {
	mk := func(id, name, set string) *cards.Card {
		return &cards.Card{ID: id, Name: name, Categories: []string{set}}
	}
	return map[string]*cards.Card{
		"ruby":          mk("ruby", "Ruby Rose", "Team RWBY"),
		"weiss-schnee":  mk("weiss-schnee", "Weiss Schnee", "Team RWBY"),
		"jaune-arc":     mk("jaune-arc", "Jaune Arc", "Team JNPR"),
		"nora":          mk("nora", "Nora Valkyrie", "Team JNPR"),
		"qrow-branwen":  mk("qrow-branwen", "Qrow Branwen", "Team STRQ"),
		"raven-branwen": mk("raven-branwen", "Raven Branwen", "Team STRQ"),
	}
}

// claimTestPlayer inserts a player and removes their rows when the test ends.
func claimTestPlayer(t *testing.T, db *models.DB, id string) {
	t.Helper()
	if err := db.Players.Insert(t.Context(), models.NewPlayer(id, "veterans-db-test")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
}

// insertVeteran inserts a veterans row, as the import CLI would. An empty
// setID or cardName means NULL.
func insertVeteran(t *testing.T, db *models.DB, discordID, setID, cardName string, importedAt time.Time) {
	t.Helper()
	row := &models.Veteran{DiscordID: discordID, ImportedAt: importedAt}
	if setID != "" {
		row.SetID = &setID
	}
	if cardName != "" {
		row.CardName = &cardName
	}
	if err := db.Veterans.Insert(t.Context(), row); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, discordID)).Delete(context.Background())
	})
}

// TestClaimSwapsAHeldBackSet: a veteran of a team that is not out yet still
// gets the whole pack, with a box of a team that is.
func TestClaimSwapsAHeldBackSet(t *testing.T) {
	db := testDB(t)
	id := "veterans-held-back-set"
	claimTestPlayer(t, db, id)
	insertVeteran(t, db, id, "Team STRQ", "Qrow", claimNow)

	held := false
	cs := claimTestCards()
	cs["qrow-branwen"].Lootable = &held
	cs["raven-branwen"].Lootable = &held

	claimed, err := claimInTx(t, db, id, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.SetID != "Team RWBY" || claimed.CardName != "" {
		t.Errorf("claimed %+v, want a Team RWBY box and no card name", claimed)
	}
	wantPack(t, db, id)
}

// claimInTx runs Claim inside its own transaction, like /begin and the
// periodic job do.
func claimInTx(t *testing.T, db *models.DB, discordID string, cs map[string]*cards.Card, now time.Time) (*Claimed, error) {
	t.Helper()
	var claimed *Claimed
	err := db.Tx(t.Context(), func(tx *models.DB) error {
		var err error
		claimed, err = Claim(t.Context(), tx, discordID, cs, now)
		return err
	})
	return claimed, err
}

// boxCounts counts a player's loot boxes by tier.
func boxCounts(t *testing.T, db *models.DB, playerID string) map[models.LootBoxType]int {
	t.Helper()
	boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[models.LootBoxType]int)
	for _, box := range boxes {
		counts[box.Type]++
	}
	return counts
}

// wantPack asserts the player holds exactly one pack: one special, PackRare
// rare and PackClassic classic boxes, plus PackLiens on top of their
// starter 500.
func wantPack(t *testing.T, db *models.DB, playerID string) {
	t.Helper()

	counts := boxCounts(t, db, playerID)
	if counts[models.LootBoxSpecial] != 1 {
		t.Errorf("%d special boxes, want 1", counts[models.LootBoxSpecial])
	}
	if counts[models.LootBoxRare] != PackRare {
		t.Errorf("%d rare boxes, want %d", counts[models.LootBoxRare], PackRare)
	}
	if counts[models.LootBoxClassic] != PackClassic {
		t.Errorf("%d classic boxes, want %d", counts[models.LootBoxClassic], PackClassic)
	}

	player, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if player.Liens != 500+PackLiens {
		t.Errorf("liens = %d, want %d", player.Liens, 500+PackLiens)
	}
}

// holdsVeteran reports whether the player holds the veteran badge.
func holdsVeteran(t *testing.T, db *models.DB, playerID string) bool {
	t.Helper()
	n, err := db.PlayerBadges.Where(
		ant.Eq(&models.PlayerBadges.PlayerID, playerID),
		ant.Eq(&models.PlayerBadges.BadgeID, "veteran"),
	).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// veteranRow reads one veterans row back.
func veteranRow(t *testing.T, db *models.DB, discordID string) *models.Veteran {
	t.Helper()
	row, err := db.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// TestClaimGrantsPack: a claim awards the veteran badge, the pack — one
// special set box, five rare, ten classic — and 10,000 Ⱡ, then stamps the
// row claimed and forgets set and card.
func TestClaimGrantsPack(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "111111111111111111"

	claimTestPlayer(t, db, discordID)
	insertVeteran(t, db, discordID, "Team RWBY", "Ruby", claimNow)

	claimed, err := claimInTx(t, db, discordID, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil {
		t.Fatal("claim returned nil for an unclaimed veteran")
	}
	if claimed.SetID != "Team RWBY" || claimed.CardName != "Ruby" {
		t.Fatalf("claimed = %+v, want Team RWBY / Ruby", claimed)
	}

	wantPack(t, db, discordID)
	if !holdsVeteran(t, db, discordID) {
		t.Error("the veteran badge was not awarded")
	}

	// The special box carries the row's set and no card.
	boxes, err := db.LootBoxes.
		Where(ant.Eq(&models.LootBoxes.PlayerID, discordID), ant.Eq(&models.LootBoxes.Type, models.LootBoxSpecial)).
		All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 {
		t.Fatalf("%d special boxes, want 1", len(boxes))
	}
	if boxes[0].SetID == nil || *boxes[0].SetID != "Team RWBY" {
		t.Fatalf("special box SetID = %v, want Team RWBY", boxes[0].SetID)
	}
	if boxes[0].CardTypeID != nil {
		t.Fatalf("special box CardTypeID = %v, want none", boxes[0].CardTypeID)
	}

	row := veteranRow(t, db, discordID)
	if row.ClaimedAt == nil || !row.ClaimedAt.Equal(claimNow) {
		t.Fatalf("claimed_at = %v, want %v", row.ClaimedAt, claimNow)
	}
	if row.SetID != nil || row.CardName != nil {
		t.Fatalf("set_id=%v card_name=%v, want both cleared", row.SetID, row.CardName)
	}
}

// TestClaimTwice: a second claim grants nothing more.
func TestClaimTwice(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "222222222222222222"

	claimTestPlayer(t, db, discordID)
	insertVeteran(t, db, discordID, "Team RWBY", "", claimNow)

	first, err := claimInTx(t, db, discordID, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("first claim returned nil")
	}

	second, err := claimInTx(t, db, discordID, cs, claimNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second != nil {
		t.Fatalf("second claim = %+v, want nil", second)
	}

	wantPack(t, db, discordID)
}

// TestClaimNoRow: no veterans row, no pack, no error.
func TestClaimNoRow(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "333333333333333333"

	claimTestPlayer(t, db, discordID)

	claimed, err := claimInTx(t, db, discordID, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if claimed != nil {
		t.Fatalf("claimed = %+v, want nil", claimed)
	}
}

// TestClaimExpired: an import older than the claim window is treated as
// absent — nothing is granted, and the row stays unclaimed for the purge.
func TestClaimExpired(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "444444444444444444"

	claimTestPlayer(t, db, discordID)
	insertVeteran(t, db, discordID, "Team RWBY", "Ruby", claimNow.Add(-366*24*time.Hour))

	claimed, err := claimInTx(t, db, discordID, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if claimed != nil {
		t.Fatalf("claimed = %+v, want nil for an expired import", claimed)
	}

	if got := boxCounts(t, db, discordID); len(got) != 0 {
		t.Errorf("boxes = %v, want none", got)
	}
	player, err := db.Players.Where(ant.Eq(&models.Players.ID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if player.Liens != 500 {
		t.Errorf("liens = %d, want the untouched starter 500", player.Liens)
	}
	if row := veteranRow(t, db, discordID); row.ClaimedAt != nil {
		t.Errorf("claimed_at = %v, want nil: the purge removes expired rows", row.ClaimedAt)
	}
}

// TestClaimAtWindowEdge: a row exactly at the claim window is still fresh —
// only an import strictly older than ClaimWindow is gone.
func TestClaimAtWindowEdge(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "555555555555555555"

	claimTestPlayer(t, db, discordID)
	insertVeteran(t, db, discordID, "Team JNPR", "", claimNow.Add(-ClaimWindow))

	claimed, err := claimInTx(t, db, discordID, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil || claimed.SetID != "Team JNPR" || claimed.CardName != "" {
		t.Fatalf("claimed = %+v, want Team JNPR with no card", claimed)
	}
	wantPack(t, db, discordID)
}

// TestClaimConcurrent: /begin and the periodic job racing on the same row
// claim exactly one pack — the row lock makes the loser see the claim.
func TestClaimConcurrent(t *testing.T) {
	db := testDB(t)
	cs := claimTestCards()
	discordID := "666666666666666666"

	claimTestPlayer(t, db, discordID)
	insertVeteran(t, db, discordID, "Team STRQ", "", claimNow)

	results := make([]*Claimed, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var claimed *Claimed
			errs[i] = db.Tx(t.Context(), func(tx *models.DB) error {
				var err error
				claimed, err = Claim(t.Context(), tx, discordID, cs, claimNow)
				return err
			})
			results[i] = claimed
		}()
	}
	wg.Wait()

	won := 0
	for i := range 2 {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if results[i] != nil {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("%d concurrent claims won, want 1", won)
	}

	wantPack(t, db, discordID)
	if !holdsVeteran(t, db, discordID) {
		t.Error("the veteran badge was not awarded")
	}
}
