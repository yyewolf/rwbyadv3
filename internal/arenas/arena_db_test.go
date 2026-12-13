package arenas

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
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// testDeps builds the app deps over a disposable database:
// TEST_DATABASE_URL=postgres://... The job client queues without running,
// and no Discord client is attached, so the message posts and refreshes
// skip themselves.
func testDeps(t *testing.T) *deps.Deps {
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

	jc, workers, err := jobs.New(pool)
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

	d := &deps.Deps{DB: db, Jobs: jc, Workers: workers, DuelLib: lib}
	if _, err := pve.NewEngine(d); err != nil {
		t.Fatal(err)
	}
	pve.RegisterWorkers(pve.Current())
	Install(d)
	return d
}

// startPlayer makes a player with a selected card, available or not.
func startPlayer(t *testing.T, d *deps.Deps, available bool) *models.Player {
	t.Helper()
	ctx := t.Context()

	// The cards table carries a foreign key to card_types. The seed matches
	// web/market/api's, which shares the database: whichever test runs first
	// writes the same row.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := d.DB.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "arenas-db-test")
	if err := d.DB.Players.Insert(ctx, p); err != nil {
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
	if err := d.DB.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := d.DB.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}
	return p
}

// insertArena writes an arena row directly, since Spawn posts a message.
func insertArena(t *testing.T, d *deps.Deps, endsAt time.Time) *models.Arena {
	t.Helper()

	a := &models.Arena{
		GuildID:   snowflake.New(time.Now()).String(),
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(ExpectedPlayers),
		Status:    models.ArenaActive,
		EndsAt:    endsAt,
	}
	if err := d.DB.Arenas.Insert(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	return a
}

// joinFights starts both players' arena fights and records how much boss
// damage their turns already dealt.
func joinFights(t *testing.T, d *deps.Deps, a *models.Arena, players ...*models.Player) []*models.PveFight {
	t.Helper()

	fights := make([]*models.PveFight, 0, len(players))
	for i, p := range players {
		f, err := Join(t.Context(), d, a.ID, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		f.BossDamage = []int{2000, 1400}[i]
		if _, err := d.DB.PveFights.UpdateMany(t.Context(), []*models.PveFight{f},
			ant.F(&models.PveFights.BossDamage),
		); err != nil {
			t.Fatal(err)
		}
		fights = append(fights, f)
	}
	return fights
}

// liensOf reads a player's wallet.
func liensOf(t *testing.T, d *deps.Deps, playerID string) int64 {
	t.Helper()
	p, err := d.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

// TestArenaConcurrentHits: ten turns hitting at once each count exactly
// once until the pool empties, end the arena once, and pay its loot once per
// participant. Hits after the win are dropped.
func TestArenaConcurrentHits(t *testing.T) {
	d := testDeps(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa := startPlayer(t, d, true)
	pb := startPlayer(t, d, true)
	fights := joinFights(t, d, arena, pa, pb)

	liensA, liensB := liensOf(t, d, pa.ID), liensOf(t, d, pb.ID)

	const hits = 10
	errCh := make(chan error, hits)
	var wg sync.WaitGroup
	for i := 0; i < hits; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := d.DB.Tx(ctx, func(tx *models.DB) error {
				_, err := pve.OnBossDamage(ctx, tx, fights[0], 400)
				return err
			})
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		if err != nil {
			t.Fatalf("hit failed: %v", err)
		}
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The row lock serialises the hits: the first that reaches the pool
	// wins the arena, and the later ones no longer count.
	want := (row.MaxHealth + 399) / 400 * 400
	if row.DamageDealt != want {
		t.Fatalf("DamageDealt = %d, want %d", row.DamageDealt, want)
	}
	if row.Status != models.ArenaWon {
		t.Fatalf("Status = %q, want won", row.Status)
	}

	// Every participant with a share is paid exactly once: a dealt 2000
	// (671 Liens), b dealt 1400 (500 Liens).
	if got := liensOf(t, d, pa.ID); got != liensA+671 {
		t.Fatalf("player a liens = %d, want %d", got, liensA+671)
	}
	if got := liensOf(t, d, pb.ID); got != liensB+500 {
		t.Fatalf("player b liens = %d, want %d", got, liensB+500)
	}

	// The open fights ended with the arena, as wins.
	for _, f := range fights {
		row, err := d.DB.PveFights.Find(ctx, f.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Status != models.PveFinished || row.Result == nil || *row.Result != models.PveResultWin {
			t.Fatalf("fight %s = %s/%v, want finished win", row.ID, row.Status, row.Result)
		}
	}

	// The top contributor got their box, once.
	boxes, err := d.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, pa.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].Type != models.LootBoxClassicGrimm {
		t.Fatalf("player a boxes = %+v, want one classic Grimm box", boxes)
	}
}

// TestArenaDeadlineLoses: an arena past its deadline is lost, and its open
// fights finish as timeouts with no loot.
func TestArenaDeadlineLoses(t *testing.T) {
	d := testDeps(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	p := startPlayer(t, d, true)

	f, err := Join(ctx, d, arena.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	liensBefore := liensOf(t, d, p.ID)

	// The deadline passes before the worker runs.
	if _, err := d.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, arena.ID)).
		Update(ctx, ant.Set(&models.Arenas.EndsAt, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}

	if err := Deadline(ctx, d, arena.ID); err != nil {
		t.Fatal(err)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.ArenaLost {
		t.Fatalf("Status = %q, want lost", row.Status)
	}

	got, err := d.DB.PveFights.Find(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.PveFinished || got.Result == nil || *got.Result != models.PveResultTimeout {
		t.Fatalf("fight = %s/%v, want finished timeout", got.Status, got.Result)
	}
	if gotLiens := liensOf(t, d, p.ID); gotLiens != liensBefore {
		t.Fatalf("liens = %d, want %d: a lost arena pays nothing", gotLiens, liensBefore)
	}
}

// TestJoinTwiceRefused: a player joins an arena once.
func TestJoinTwiceRefused(t *testing.T) {
	d := testDeps(t)

	arena := insertArena(t, d, time.Now().Add(Duration))
	p := startPlayer(t, d, true)

	if _, err := Join(t.Context(), d, arena.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(t.Context(), d, arena.ID, p.ID); !errors.Is(err, ErrAlreadyJoined) {
		t.Fatalf("error = %v, want ErrAlreadyJoined", err)
	}
}
