package veterans

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// importCSV runs one import over csv text.
func importCSV(t *testing.T, db *models.DB, csvText string) (ImportCounts, error) {
	t.Helper()
	return Import(t.Context(), db, strings.NewReader(csvText))
}

// cleanImported removes the veterans rows a test created through the import.
func cleanImported(t *testing.T, db *models.DB, discordIDs ...string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = db.Veterans.Where(ant.In(&models.Veterans.DiscordID, discordIDs...)).Delete(context.Background())
	})
}

// TestImportCounts: three rows insert once, then land as already present —
// an empty card_name stays NULL and imported_at comes from the database.
func TestImportCounts(t *testing.T) {
	db := testDB(t)
	const csvText = `discord_id,set_id,card_name
211111111111111111,Team RWBY,Ruby
221111111111111111,Team JNPR,
231111111111111111,Team STRQ,Qrow
`
	cleanImported(t, db, "211111111111111111", "221111111111111111", "231111111111111111")

	counts, err := importCSV(t, db, csvText)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Read != 3 || counts.Inserted != 3 || counts.Present != 0 {
		t.Fatalf("counts = %+v, want read 3, inserted 3, present 0", counts)
	}

	// An empty card_name is a NULL: the set was picked at random.
	row := veteranRow(t, db, "221111111111111111")
	if row.SetID == nil || *row.SetID != "Team JNPR" || row.CardName != nil {
		t.Fatalf("row = set %v card %v, want Team JNPR with no card", row.SetID, row.CardName)
	}
	// The database stamps imported_at: the import leaves it to the default.
	if row.ImportedAt.IsZero() {
		t.Error("imported_at is zero, want the database default")
	}

	// Running the import again inserts nothing and resets nothing.
	again, err := importCSV(t, db, csvText)
	if err != nil {
		t.Fatal(err)
	}
	if again.Read != 3 || again.Inserted != 0 || again.Present != 3 {
		t.Fatalf("second run counts = %+v, want read 3, inserted 0, present 3", again)
	}
}

// TestImportKeepsClaim: re-importing over a claimed row leaves the claim
// stamp alone and the cleared set and card cleared — no second pack.
func TestImportKeepsClaim(t *testing.T) {
	db := testDB(t)
	discordID := "241111111111111111"

	// The import ran earlier, then the veteran claimed their pack: the row
	// is stamped and carries nothing left to claim — a claim clears set
	// and card when it stamps.
	imported := claimNow.Add(-time.Hour)
	insertVeteran(t, db, discordID, "Team RWBY", "Ruby", imported)
	stamp := claimNow.Add(-30 * time.Minute)
	if _, err := db.Veterans.
		Where(ant.Eq(&models.Veterans.DiscordID, discordID)).
		Update(t.Context(),
			ant.Set(&models.Veterans.ClaimedAt, &stamp),
			ant.Set(&models.Veterans.SetID, nil),
			ant.Set(&models.Veterans.CardName, nil),
		); err != nil {
		t.Fatal(err)
	}

	counts, err := importCSV(t, db, "discord_id,set_id,card_name\n"+discordID+",Team RWBY,Ruby\n")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Read != 1 || counts.Inserted != 0 || counts.Present != 1 {
		t.Fatalf("counts = %+v, want read 1, inserted 0, present 1", counts)
	}

	row := veteranRow(t, db, discordID)
	if row.ClaimedAt == nil || !row.ClaimedAt.Equal(stamp) {
		t.Fatalf("claimed_at = %v, want %v: the import must not reset a claim", row.ClaimedAt, stamp)
	}
	if row.SetID != nil || row.CardName != nil {
		t.Fatalf("set_id=%v card_name=%v, want still cleared", row.SetID, row.CardName)
	}
}

// TestImportRejectsBadSet: a set that is not a main set fails the whole
// import with the line number — nothing is written, not even the good row
// before it.
func TestImportRejectsBadSet(t *testing.T) {
	db := testDB(t)
	const csvText = `discord_id,set_id,card_name
251111111111111111,Team RWBY,Ruby
261111111111111111,Team CFVY,Coco
`
	_, err := importCSV(t, db, csvText)
	if err == nil {
		t.Fatal("the import accepted a row whose set is not a main set")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("error = %q, want it to name line 3", err.Error())
	}

	n, err := db.Veterans.
		Where(ant.In(&models.Veterans.DiscordID, "251111111111111111", "261111111111111111")).
		Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows written, want none: a rejected import writes nothing", n)
	}
}

// TestImportRejectsBadID: a discord id that is not a bare number fails the
// whole import with the line number, never the value.
func TestImportRejectsBadID(t *testing.T) {
	db := testDB(t)
	const csvText = `discord_id,set_id,card_name
251111111111111111,Team RWBY,Ruby
not-a-number,Team JNPR,Jaune
`
	_, err := importCSV(t, db, csvText)
	if err == nil {
		t.Fatal("the import accepted a row whose discord id is not a number")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("error = %q, want it to name line 3", err.Error())
	}

	n, err := db.Veterans.
		Where(ant.In(&models.Veterans.DiscordID, "251111111111111111")).
		Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows written, want none: a rejected import writes nothing", n)
	}
}
