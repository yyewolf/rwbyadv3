package pve

import (
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testEngine builds the engine over a disposable database:
// TEST_DATABASE_URL=postgres://... The job client queues without running, so
// the scheduled deadline jobs pile up harmlessly.
func testEngine(t *testing.T) (*Engine, *models.DB) {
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
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	jc, _, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	cards.Cards = cs
	lib, err := duel.NewLibrary(cs, duel.DefaultRules())
	if err != nil {
		t.Fatalf("compile library: %v", err)
	}

	e, err := NewEngine(Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, Jobs: jc, DuelLib: lib})
	if err != nil {
		t.Fatal(err)
	}
	return e, db
}

// startPlayer makes a player with a selected card, available or not.
func startPlayer(t *testing.T, db *models.DB, available bool) (*models.Player, *models.Card) {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// web/market's, which shares the database: whichever test runs first
	// writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:        p.ID,
		CardType:        "ruby",
		Available:       available,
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
	return p, card
}

// TestStartRefusesUnavailableCard: a selected card that is on a mission,
// listed or deleted never enters a fight.
func TestStartRefusesUnavailableCard(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, false)

	_, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if !errors.Is(err, ErrCardUnavailable) {
		t.Fatalf("error = %v, want ErrCardUnavailable", err)
	}
}

// TestStartOnlyOneActive: a player fights one Grimm at a time.
func TestStartOnlyOneActive(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, true)

	f, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "sabyr", 10); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("error = %v, want ErrNotOpen", err)
	}

	got, err := e.OpenFight(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != f.ID {
		t.Fatalf("OpenFight = %+v, want fight %s", got, f.ID)
	}
}

// TestPickTwiceSameTurn: two clicks on the same turn resolve it once. The
// row lock serialises them and the turn check refuses the second.
func TestPickTwiceSameTurn(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, true)

	f, err := e.Start(t.Context(), p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if err != nil {
		t.Fatal(err)
	}

	fight, err := e.Fight(f)
	if err != nil {
		t.Fatal(err)
	}
	choice := duels.ChoiceString(fight.Choices(duel.SideA)[0])

	const goroutines = 2
	errCh := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.Pick(t.Context(), f.ID, p.ID, choice, 1)
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want exactly one: %v", len(errs), errs)
	}

	row, err := db.PveFights.Find(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(row.Choices.V) != 1 {
		t.Fatalf("%d turns stored, want exactly 1", len(row.Choices.V))
	}
}

// arenaRow writes an active arena and its kind=arena fight row for the
// player, the way internal/arenas creates them.
func arenaRow(t *testing.T, db *models.DB, p *models.Player, card *models.Card) *models.PveFight {
	t.Helper()

	arena := &models.Arena{
		GuildID:   snowflake.New(time.Now()).String(),
		BossType:  "beowolf",
		BossLevel: 10,
		MaxHealth: 1000,
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(time.Hour),
	}
	if err := db.Arenas.Insert(t.Context(), arena); err != nil {
		t.Fatal(err)
	}
	f := &models.PveFight{
		PlayerID: p.ID,
		CardID:   card.ID,
		Kind:     models.PveKindArena,
		ArenaID:  &arena.ID,
		Seed:     1,
		Status:   models.PveActive,
	}
	if err := db.PveFights.Insert(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	return f
}

// TestStartSoloStartsAndResumes: the first call starts a fight against a
// random Grimm, the second returns that fight as resumed.
func TestStartSoloStartsAndResumes(t *testing.T) {
	e, db := testEngine(t)
	p, _ := startPlayer(t, db, true)

	f, resumed, err := e.StartSolo(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed {
		t.Fatal("first StartSolo resumed an existing fight")
	}
	def := cards.Cards[f.Fighters.V[grimmSide].CardType]
	if def == nil || def.Type != cards.CardTypeGrimm {
		t.Fatalf("grimm card = %q, want a grimm card", f.Fighters.V[grimmSide].CardType)
	}

	got, resumed, err := e.StartSolo(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !resumed {
		t.Fatal("second StartSolo started a new fight")
	}
	if got.ID != f.ID {
		t.Fatalf("resumed fight = %s, want %s", got.ID, f.ID)
	}
}

// TestStartSoloNoCard: a player without a selected card cannot start.
func TestStartSoloNoCard(t *testing.T) {
	e, db := testEngine(t)
	p := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if _, _, err := e.StartSolo(t.Context(), p.ID); !errors.Is(err, ErrNoSelectedCard) {
		t.Fatalf("error = %v, want ErrNoSelectedCard", err)
	}
}

// TestOpenSoloIgnoresArenaRows: an active arena fight is not a solo fight,
// so OpenSolo stays empty while only an arena row is open.
func TestOpenSoloIgnoresArenaRows(t *testing.T) {
	e, db := testEngine(t)
	p, card := startPlayer(t, db, true)
	arenaRow(t, db, p, card)

	got, err := e.OpenSolo(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("OpenSolo = %s, want nil while only an arena row is open", got.ID)
	}
}

// TestFleeIgnoresArenaRows: fleeing leaves arena fights to their arena.
func TestFleeIgnoresArenaRows(t *testing.T) {
	e, db := testEngine(t)
	p, card := startPlayer(t, db, true)
	f := arenaRow(t, db, p, card)

	if err := e.Flee(t.Context(), p.ID); err != nil {
		t.Fatal(err)
	}

	got, err := db.PveFights.Find(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.PveActive {
		t.Fatalf("arena fight status = %q, want still active", got.Status)
	}
}

// TestRewardsLeft: the daily cap minus the fights already rewarded, floored
// at 0. A player without a limits row has the full cap.
func TestRewardsLeft(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()

	none := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(ctx, none); err != nil {
		t.Fatal(err)
	}
	left, err := e.RewardsLeft(ctx, none.ID)
	if err != nil || left != MaxRewardsPerDay {
		t.Fatalf("RewardsLeft with no limits row = %d, %v, want %d", left, err, MaxRewardsPerDay)
	}

	some := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(ctx, some); err != nil {
		t.Fatal(err)
	}
	if err := db.PlayerLimits.Insert(ctx, &models.PlayerLimit{PlayerID: some.ID, GrimmRewardedToday: 3}); err != nil {
		t.Fatal(err)
	}
	left, err = e.RewardsLeft(ctx, some.ID)
	if err != nil || left != 7 {
		t.Fatalf("RewardsLeft at 3 rewarded = %d, %v, want 7", left, err)
	}

	all := models.NewPlayer(snowflake.New(time.Now()).String(), "pve-db-test")
	if err := db.Players.Insert(ctx, all); err != nil {
		t.Fatal(err)
	}
	if err := db.PlayerLimits.Insert(ctx, &models.PlayerLimit{PlayerID: all.ID, GrimmRewardedToday: 12}); err != nil {
		t.Fatal(err)
	}
	left, err = e.RewardsLeft(ctx, all.ID)
	if err != nil || left != 0 {
		t.Fatalf("RewardsLeft at 12 rewarded = %d, %v, want 0", left, err)
	}
}

// TestRewardKeepsDungeonRuns: the limits row a first reward creates comes
// with the day's dungeon runs.
func TestRewardKeepsDungeonRuns(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()
	p, _ := startPlayer(t, db, true)

	f, err := e.Start(ctx, p.ID, models.PveKindSolo, nil, "beowolf", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Tx(ctx, func(tx *models.DB) error {
		_, _, err := e.grantRewardsTx(ctx, tx, f)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, p.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if limits.GrimmRewardedToday != 1 || limits.DungeonsLeft != models.MaxDungeons {
		t.Errorf("rewarded today %d, dungeon runs left %d, want 1 and %d", limits.GrimmRewardedToday, limits.DungeonsLeft, models.MaxDungeons)
	}
}
