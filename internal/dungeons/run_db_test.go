package dungeons

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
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

// startPlayer makes a player with a selected card, like the arena tests do.
func startPlayer(t *testing.T, db *models.DB) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// web/market/api's, which shares the database: whichever test runs first
	// writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "dungeons-db-test")
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:        p.ID,
		CardType:        "ruby",
		Available:       true,
		Level:           10,
		IndividualValue: 50,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Dungeons.Where(ant.Eq(&models.Dungeons.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})

	return p, card
}

// insertRun writes an active run row the way /dungeons creates it.
func insertRun(t *testing.T, db *models.DB, playerID string, cardID uuid.UUID) *models.Dungeon {
	t.Helper()

	run := &models.Dungeon{
		PlayerID:   playerID,
		Seed:       42,
		GuildID:    snowflake.New(time.Now()).String(),
		ChannelID:  snowflake.New(time.Now()).String(),
		CardID:     cardID,
		LastSeenAt: time.Now(),
	}
	if err := db.Dungeons.Insert(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	return run
}

// startPickups is what a run that cleared three rooms took: 151 Liens, one
// classic box and three classic grimm boxes, recorded before the tiers
// merged. The legacy grimm kind still pays as classic.
var startPickups = []models.DungeonPickup{
	{ID: "r1-k0", Kind: "liens", Amount: 101},
	{ID: "r2-k0", Kind: "liens", Amount: 50},
	{ID: "r3-k0", Kind: "liens", Amount: 0},
	{ID: "r1-c", Kind: "box:classic", Amount: 1},
	{ID: "r2-c", Kind: "box:classic_grimm", Amount: 3},
}

// TestFinishPaysOnce: finishing a won run marks it won, pays the Liens and
// the boxes, and gives the card 20 XP per room cleared.
func TestFinishPaysOnce(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if err := Save(ctx, db, run.ID, 4, 80, []int{0, 1, 2}, nil, startPickups); err != nil {
		t.Fatal(err)
	}

	liensBefore := liensOf(t, db, p.ID)

	reward, err := Finish(ctx, db, run.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if reward == nil {
		t.Fatal("Finish returned no reward")
	}
	if !reward.Won || reward.Liens != 151+BonusLiens || reward.Boxes[models.LootBoxClassic] != 5 {
		t.Fatalf("reward = %+v, want won, %d Liens and 5 classic boxes", reward, 151+BonusLiens)
	}

	row, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DungeonWon || row.EndedAt == nil {
		t.Fatalf("run = status %q, ended %v; want won with a time", row.Status, row.EndedAt)
	}

	if got := liensOf(t, db, p.ID); got != liensBefore+151+BonusLiens {
		t.Fatalf("liens = %d, want %d", got, liensBefore+151+BonusLiens)
	}

	boxes := lootBoxesOf(t, db, p.ID)
	if boxes[models.LootBoxClassic] != 5 {
		t.Fatalf("loot boxes = %v, want 5 classic: the taken four plus the bonus", boxes)
	}

	got, err := db.Cards.Find(ctx, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExperiencePoints != 60 {
		t.Fatalf("card XP = %d, want 60: 20 per room over 3 rooms", got.ExperiencePoints)
	}
}

// TestFinishTwicePaysOnce: the end of a fight racing the abandon job must
// pay once. The second finish finds the row finished and pays nothing.
func TestFinishTwicePaysOnce(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if err := Save(ctx, db, run.ID, run.Room, run.HP, []int{0, 1, 2}, nil, startPickups); err != nil {
		t.Fatal(err)
	}

	liensBefore := liensOf(t, db, p.ID)

	first, err := Finish(ctx, db, run.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("the first finish returned no reward")
	}

	second, err := Finish(ctx, db, run.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if second != nil {
		t.Fatalf("the second finish paid again: %+v", second)
	}

	if got := liensOf(t, db, p.ID); got != liensBefore+151+BonusLiens {
		t.Fatalf("liens = %d, want %d: paid once", got, liensBefore+151+BonusLiens)
	}
	boxes := lootBoxesOf(t, db, p.ID)
	if boxes[models.LootBoxClassic] != 5 {
		t.Fatalf("loot boxes = %v, want the first finish's only", boxes)
	}
	got, err := db.Cards.Find(ctx, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExperiencePoints != 60 {
		t.Fatalf("card XP = %d, want 60: granted once", got.ExperiencePoints)
	}
}

// TestFinishIgnoresFinished: Finish on a row that already ended is a no-op,
// whatever the asked outcome.
func TestFinishIgnoresFinished(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if err := Save(ctx, db, run.ID, run.Room, run.HP, nil, nil, startPickups); err != nil {
		t.Fatal(err)
	}

	liensBefore := liensOf(t, db, p.ID)

	if _, err := Finish(ctx, db, run.ID, true); err != nil {
		t.Fatal(err)
	}
	reward, err := Finish(ctx, db, run.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if reward != nil {
		t.Fatalf("finishing a finished run paid %+v", reward)
	}

	row, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DungeonWon {
		t.Fatalf("status = %q, want won: the first finish stands", row.Status)
	}
	if got := liensOf(t, db, p.ID); got != liensBefore+151+BonusLiens {
		t.Fatalf("liens = %d, want %d", got, liensBefore+151+BonusLiens)
	}
}

// TestSaveIgnoresFinished: saving a finished run changes nothing — the
// payout already wrote what the row keeps.
func TestSaveIgnoresFinished(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if err := Save(ctx, db, run.ID, run.Room, run.HP, []int{0, 1, 2}, nil, startPickups); err != nil {
		t.Fatal(err)
	}
	if _, err := Finish(ctx, db, run.ID, false); err != nil {
		t.Fatal(err)
	}

	before, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := Save(ctx, db, run.ID, 9, 5, []int{9}, []string{"9-x"}, []models.DungeonPickup{
		{ID: "r9-k0", Kind: "liens", Amount: 999},
	}); err != nil {
		t.Fatal(err)
	}

	after, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Room != before.Room || after.HP != before.HP {
		t.Fatalf("room/HP changed on a finished run: %d/%v -> %d/%v", before.Room, before.HP, after.Room, after.HP)
	}
	if len(after.Taken.V) != len(before.Taken.V) || after.Taken.V[0].Amount != before.Taken.V[0].Amount {
		t.Fatalf("taken changed on a finished run: %+v -> %+v", before.Taken.V, after.Taken.V)
	}
	if !after.LastSeenAt.Equal(before.LastSeenAt) {
		t.Fatalf("LastSeenAt moved on a finished run: %v -> %v", before.LastSeenAt, after.LastSeenAt)
	}
}

// TestSaveUpdatesActiveRun: a save of an active run keeps the progress and
// refreshes LastSeenAt.
func TestSaveUpdatesActiveRun(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if _, err := db.Dungeons.
		Where(ant.Eq(&models.Dungeons.ID, run.ID)).
		Update(ctx, ant.Set(&models.Dungeons.LastSeenAt, time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}

	cleared := []int{0, 1, 2, 5}
	opened := []string{"3-2"}
	taken := []models.DungeonPickup{{ID: "r1-k0", Kind: "liens", Amount: 25}}
	if err := Save(ctx, db, run.ID, 3, 42.5, cleared, opened, taken); err != nil {
		t.Fatal(err)
	}

	row, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Room != 3 || row.HP != 42.5 {
		t.Fatalf("room/HP = %d/%v, want 3/42.5", row.Room, row.HP)
	}
	if len(row.Cleared.V) != 4 || row.Cleared.V[3] != 5 {
		t.Fatalf("cleared = %v, want %v", row.Cleared.V, cleared)
	}
	if len(row.Opened.V) != 1 || row.Opened.V[0] != "3-2" {
		t.Fatalf("opened = %v, want %v", row.Opened.V, opened)
	}
	if len(row.Taken.V) != 1 || row.Taken.V[0] != taken[0] {
		t.Fatalf("taken = %+v, want %+v", row.Taken.V, taken)
	}
	if row.LastSeenAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("LastSeenAt = %v, want refreshed", row.LastSeenAt)
	}
	if row.Status != models.DungeonActive {
		t.Fatalf("status = %q, want active", row.Status)
	}
}

// TestOneActiveRunPerPlayer: a second active run for the same player
// violates the partial unique index, while a finished one may coexist.
func TestOneActiveRunPerPlayer(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	insertRun(t, db, p.ID, card.ID)

	err := db.Dungeons.Insert(ctx, &models.Dungeon{
		PlayerID:   p.ID,
		Seed:       43,
		CardID:     card.ID,
		LastSeenAt: time.Now(),
	})
	if err == nil {
		t.Fatal("a second active run was accepted")
	}
	if !ant.IsUniqueViolation(err) {
		t.Fatalf("err = %v, want a unique violation", err)
	}

	if err := db.Dungeons.Insert(ctx, &models.Dungeon{
		PlayerID:   p.ID,
		Seed:       44,
		Status:     models.DungeonLost,
		CardID:     card.ID,
		LastSeenAt: time.Now(),
		EndedAt:    ptrTime(time.Now()),
	}); err != nil {
		t.Fatalf("a finished run was rejected: %v", err)
	}
}

// TestActiveRun: ActiveRun finds the player's one active run, and none for
// a player without one.
func TestActiveRun(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)

	got, err := ActiveRun(ctx, db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != run.ID {
		t.Fatalf("ActiveRun = %+v, want the run just created", got)
	}

	if _, err := db.Dungeons.
		Where(ant.Eq(&models.Dungeons.ID, run.ID)).
		Update(ctx,
			ant.Set(&models.Dungeons.Status, models.DungeonLost),
			ant.Set(&models.Dungeons.EndedAt, ptrTime(time.Now()))); err != nil {
		t.Fatal(err)
	}

	got, err = ActiveRun(ctx, db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("ActiveRun = %+v after the run ended, want nil", got)
	}
}

// TestFinishLostPaysHalf: a knockout pays half of each kind, rounded down.
func TestFinishLostPaysHalf(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	if err := Save(ctx, db, run.ID, run.Room, run.HP, []int{0, 1, 2}, nil, startPickups); err != nil {
		t.Fatal(err)
	}

	liensBefore := liensOf(t, db, p.ID)

	reward, err := Finish(ctx, db, run.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if reward == nil || reward.Won {
		t.Fatalf("reward = %+v, want a lost one", reward)
	}
	if reward.Liens != 75 {
		t.Fatalf("Liens = %d, want 75", reward.Liens)
	}

	if got := liensOf(t, db, p.ID); got != liensBefore+75 {
		t.Fatalf("liens = %d, want %d", got, liensBefore+75)
	}
	boxes := lootBoxesOf(t, db, p.ID)
	if boxes[models.LootBoxClassic] != 2 {
		t.Fatalf("loot boxes = %v, want 2 classic: half of four", boxes)
	}

	row, err := db.Dungeons.Find(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DungeonLost || row.EndedAt == nil {
		t.Fatalf("run = status %q, ended %v; want lost with a time", row.Status, row.EndedAt)
	}
}

// TestFinishWonPaysDust: a won run's taken crystal is credited to the
// player's Dust balance, with one dust.change row naming the dungeon and
// the run.
func TestFinishWonPaysDust(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	taken := append(append([]models.DungeonPickup(nil), startPickups...),
		models.DungeonPickup{ID: "r4-d", Kind: "dust", Amount: 2},
	)
	if err := Save(ctx, db, run.ID, 4, 80, []int{0, 1, 2}, nil, taken); err != nil {
		t.Fatal(err)
	}

	dustBefore := dustOf(t, db, p.ID)

	reward, err := Finish(ctx, db, run.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if reward == nil || !reward.Won || reward.Dust != 2 {
		t.Fatalf("reward = %+v, want won with 2 Dust", reward)
	}
	if got := dustOf(t, db, p.ID); got != dustBefore+2 {
		t.Fatalf("dust = %d, want %d", got, dustBefore+2)
	}

	evs := dustChangesOf(t, db, p.ID)
	if len(evs) != 1 {
		t.Fatalf("%d dust.change rows, want 1", len(evs))
	}
	if evs[0].Source != string(ledger.SourceDungeon) || evs[0].DustDelta != 2 {
		t.Errorf("dust.change = source %q delta %d, want source %q delta 2",
			evs[0].Source, evs[0].DustDelta, ledger.SourceDungeon)
	}
	if evs[0].RefID == nil || *evs[0].RefID != run.ID.String() {
		t.Errorf("dust.change ref = %v, want the run %s", evs[0].RefID, run.ID)
	}
}

// TestFinishLostPaysNoDust: a knocked-out run's crystal pays nothing — the
// Dust balance and the ledger are untouched, while the Liens keep their
// half.
func TestFinishLostPaysNoDust(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	p, card := startPlayer(t, db)

	run := insertRun(t, db, p.ID, card.ID)
	taken := append(append([]models.DungeonPickup(nil), startPickups...),
		models.DungeonPickup{ID: "r4-d", Kind: "dust", Amount: 2},
	)
	if err := Save(ctx, db, run.ID, run.Room, run.HP, []int{0, 1, 2}, nil, taken); err != nil {
		t.Fatal(err)
	}

	dustBefore := dustOf(t, db, p.ID)
	liensBefore := liensOf(t, db, p.ID)

	reward, err := Finish(ctx, db, run.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if reward == nil || reward.Won {
		t.Fatalf("reward = %+v, want a lost one", reward)
	}
	if reward.Dust != 0 {
		t.Fatalf("reward Dust = %d, want 0", reward.Dust)
	}
	if got := dustOf(t, db, p.ID); got != dustBefore {
		t.Fatalf("dust = %d, want %d: a knockout pays none", got, dustBefore)
	}
	if got := liensOf(t, db, p.ID); got != liensBefore+75 {
		t.Fatalf("liens = %d, want %d: the Liens still pay half", got, liensBefore+75)
	}
	if evs := dustChangesOf(t, db, p.ID); len(evs) != 0 {
		t.Fatalf("%d dust.change rows, want 0", len(evs))
	}
}

func liensOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()

	p, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

func dustOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()

	p, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return p.Dust
}

// dustChangesOf lists the player's dust.change ledger rows.
func dustChangesOf(t *testing.T, db *models.DB, playerID string) []*models.Event {
	t.Helper()

	evs, err := db.Events.Where(
		ant.Eq(&models.Events.PlayerID, playerID),
		ant.Eq(&models.Events.Kind, string(ledger.KindDustChange)),
	).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func lootBoxesOf(t *testing.T, db *models.DB, playerID string) map[models.LootBoxType]int {
	t.Helper()

	boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, playerID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	counts := make(map[models.LootBoxType]int, len(boxes))
	for _, box := range boxes {
		counts[box.Type]++
	}
	return counts
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
