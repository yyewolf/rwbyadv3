package onboarding

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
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

// beginNow pins the clock the creation claims at.
var beginNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// beginTestCards is a hand-built library: two families carry Team RWBY, so
// a veteran's set box can be granted.
func beginTestCards() map[string]*cards.Card {
	ruby := &cards.Card{ID: "ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY"}}
	weiss := &cards.Card{ID: "weiss-schnee", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}}
	return map[string]*cards.Card{"ruby": ruby, "weiss-schnee": weiss}
}

// beginTestPlayer removes everything a creation left behind when the test
// ends, including the events the creation records. The daily, the github
// star and the limits rows reference the player with a plain foreign key,
// so they have to go before the player row does.
func beginTestPlayer(t *testing.T, db *models.DB, id string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
		_, _ = db.Dailies.Where(ant.Eq(&models.Dailies.PlayerID, id)).Delete(ctx)
		_, _ = db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
}

// insertFakeVeteran inserts a veterans row, as the import CLI would.
func insertFakeVeteran(t *testing.T, db *models.DB, discordID string) {
	t.Helper()
	set, name := "Team RWBY", "Ruby"
	if err := db.Veterans.Insert(t.Context(), &models.Veteran{
		DiscordID:  discordID,
		SetID:      &set,
		CardName:   &name,
		ImportedAt: beginNow,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, discordID)).Delete(context.Background())
	})
}

// TestBeginClaimsVeteranPack: a fake veteran row turns the creation into a
// claim — the pack on top of the starter rows, the badge, the row cleared —
// and the reply carries the welcome-back text.
func TestBeginClaimsVeteranPack(t *testing.T) {
	db := testDB(t)
	cs := beginTestCards()
	discordID := "777777777777777777"

	insertFakeVeteran(t, db, discordID)
	beginTestPlayer(t, db, discordID)

	st := newStarter(discordID, "veteran")
	claim, err := createPlayerTx(t.Context(), db, st, cs, beginNow)
	if err != nil {
		t.Fatal(err)
	}
	if claim == nil {
		t.Fatal("the creation did not claim the veteran pack")
	}
	if claim.SetID != "Team RWBY" || claim.CardName != "Ruby" {
		t.Fatalf("claim = %+v, want Team RWBY / Ruby", claim)
	}

	player, err := db.Players.Where(ant.Eq(&models.Players.ID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if player.Liens != 500+veterans.PackLiens {
		t.Errorf("liens = %d, want the starter 500 plus %d", player.Liens, veterans.PackLiens)
	}

	// The starter box plus the pack: one special, five rare, and the
	// starter classic among eleven.
	boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, discordID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[models.LootBoxType]int)
	for _, box := range boxes {
		counts[box.Type]++
	}
	if counts[models.LootBoxClassic] != 1+veterans.PackClassic {
		t.Errorf("classic boxes = %d, want the starter one plus %d", counts[models.LootBoxClassic], veterans.PackClassic)
	}
	if counts[models.LootBoxRare] != veterans.PackRare {
		t.Errorf("rare boxes = %d, want %d", counts[models.LootBoxRare], veterans.PackRare)
	}
	if counts[models.LootBoxSpecial] != 1 {
		t.Errorf("special boxes = %d, want 1", counts[models.LootBoxSpecial])
	}

	badges, err := db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, discordID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(badges) != 1 || badges[0].BadgeID != "veteran" {
		t.Errorf("badges = %+v, want only the veteran badge", badges)
	}

	row, err := db.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if row.ClaimedAt == nil || row.SetID != nil || row.CardName != nil {
		t.Errorf("veterans row claimed=%v set=%v card=%v, want claimed with set and card cleared",
			row.ClaimedAt, row.SetID, row.CardName)
	}

	// The welcome-back text names the pack, with the character known.
	text := veterans.WelcomeBack(claim)
	for _, want := range []string{
		"Welcome back, hunter. You played RWBY Adventures before",
		"🎖️ Veteran badge",
		fmt.Sprintf("%d rare boxes", veterans.PackRare),
		fmt.Sprintf("%d classic boxes", veterans.PackClassic),
		fmt.Sprintf("%dⱠ", veterans.PackLiens),
		"Your Ruby's been waiting for you: here's a Team RWBY box.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("welcome-back text misses %q:\n%s", want, text)
		}
	}

	// A set picked at random still names the team.
	random := veterans.WelcomeBack(&veterans.Claimed{SetID: "Team JNPR"})
	if !strings.Contains(random, "Here's a Team JNPR box.") {
		t.Errorf("welcome-back text for a random set misses the box line:\n%s", random)
	}
}

// TestBeginWithoutVeteran: a player with no veterans row gets the plain
// starter, no claim.
func TestBeginWithoutVeteran(t *testing.T) {
	db := testDB(t)
	cs := beginTestCards()
	discordID := "888888888888888888"

	beginTestPlayer(t, db, discordID)

	st := newStarter(discordID, "rookie")
	claim, err := createPlayerTx(t.Context(), db, st, cs, beginNow)
	if err != nil {
		t.Fatal(err)
	}
	if claim != nil {
		t.Fatalf("claim = %+v, want nil", claim)
	}

	player, err := db.Players.Where(ant.Eq(&models.Players.ID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if player.Liens != 500 {
		t.Errorf("liens = %d, want the starter 500", player.Liens)
	}
	n, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, discordID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d boxes, want the single starter box", n)
	}
}

// TestBeginRecordsStartingLiens: the starting liens are a balance like any
// other, so the creation records the liens.change row the supply rule needs:
// for the new player SUM(liens_delta) == liens + liens_in_auction.
func TestBeginRecordsStartingLiens(t *testing.T) {
	db := testDB(t)
	cs := beginTestCards()
	discordID := "999999999999999999"

	beginTestPlayer(t, db, discordID)

	st := newStarter(discordID, "starter")
	if _, err := createPlayerTx(t.Context(), db, st, cs, beginNow); err != nil {
		t.Fatal(err)
	}

	player, err := db.Players.Where(ant.Eq(&models.Players.ID, discordID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	evs, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, discordID),
		ant.Eq(&models.Events.Kind, string(ledger.KindLiensChange)),
		ant.Eq(&models.Events.Source, string(ledger.SourceBegin)),
	).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sum := int64(0)
	for _, e := range evs {
		sum += e.LiensDelta
	}
	if sum != player.Liens+player.LiensInAuction {
		t.Fatalf("SUM(liens_delta) = %d, liens + liens_in_auction = %d", sum, player.Liens+player.LiensInAuction)
	}
	if len(evs) != 1 || evs[0].LiensDelta != 500 {
		t.Fatalf("got %d SourceBegin rows (sum %+d), want one liens.change of +500", len(evs), sum)
	}
}

// TestBeginTwiceIsExists: the second start of the same Discord user creates
// nothing and answers ErrExists, so the command and the Activity can both
// call Begin without checking first.
func TestBeginTwiceIsExists(t *testing.T) {
	db := testDB(t)
	cs := beginTestCards()
	discordID := "666666666666666666"

	beginTestPlayer(t, db, discordID)

	res, err := Begin(t.Context(), db, discordID, "first", ViaActivity, cs, beginNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Player.ID != discordID || res.Claim != nil {
		t.Fatalf("result = %+v, want the new player and no claim", res)
	}
	joined, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, discordID),
		ant.Eq(&models.Events.Kind, string(ledger.KindPlayerJoined)),
	).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprint(joined.Data), "activity") {
		t.Errorf("player.joined data = %v, want the activity door", joined.Data)
	}

	if _, err := Begin(t.Context(), db, discordID, "second", ViaCommand, cs, beginNow); !errors.Is(err, ErrExists) {
		t.Fatalf("second Begin err = %v, want ErrExists", err)
	}
	n, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, discordID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d boxes after two starts, want the single starter box", n)
	}
}
