package duels

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testEngine builds the engine over a disposable database:
// TEST_DATABASE_URL=postgres://... The job client queues without running.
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

// duelist makes a player with a selected ruby card.
func duelist(t *testing.T, db *models.DB) *models.Player {
	t.Helper()
	ctx := t.Context()

	// Same seed as web/market's test, which shares the database.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	id := snowflake.New(time.Now())
	p := models.NewPlayer(id.String(), "duels-db-test")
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
	loaded, err := db.LoadPlayer(ctx, id, models.WithSelectedCard)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// TestDuelFlowPersists plays challenge, accept, one turn and a forfeit
// through the engine and checks every step reached the row: the bot's DB
// contexts do not track changes, so each write must be explicit.
func TestDuelFlowPersists(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()
	a, b := duelist(t, db), duelist(t, db)

	d, err := e.CreateChallenge(ctx, a, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Accept(ctx, d.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	row, err := db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DuelActive || len(row.Fighters.V) != 2 {
		t.Fatalf("after accept: status %q, %d fighters", row.Status, len(row.Fighters.V))
	}

	fight, err := e.Fight(row)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range []*models.Player{a, b} {
		choice := ChoiceString(fight.Choices(duel.Side(i))[0])
		if _, err := e.Pick(ctx, d.ID, p.ID, choice); err != nil {
			t.Fatal(err)
		}
	}
	row, err = db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status == models.DuelActive && len(row.Choices.V) != 1 {
		t.Fatalf("after one turn: %d choices stored", len(row.Choices.V))
	}

	if row.Status == models.DuelActive {
		if _, _, err := e.Forfeit(ctx, d.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		row, err = db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	if row.Status != models.DuelFinished || row.WinnerID == nil {
		t.Fatalf("after forfeit: status %q, winner %v", row.Status, row.WinnerID)
	}
}

// TestTurnTimeoutResolvesTurn lets a turn deadline pass with one side
// picked: the missing side gets the default, the turn is played once and
// stored, and the duel goes on. The timeout once resolved the turn in the
// state machine and again in the engine, which panicked on the cleared pair.
func TestTurnTimeoutResolvesTurn(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()
	a, b := duelist(t, db), duelist(t, db)

	d, err := e.CreateChallenge(ctx, a, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Accept(ctx, d.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	row, err := db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fight, err := e.Fight(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pick(ctx, d.ID, a.ID, ChoiceString(fight.Choices(duel.SideA)[0])); err != nil {
		t.Fatal(err)
	}

	if err := e.TurnTimeout(ctx, d.ID, 1); err != nil {
		t.Fatal(err)
	}

	row, err = db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(row.Choices.V) != 1 {
		t.Fatalf("after the timeout: %d turns stored, want 1", len(row.Choices.V))
	}
	if row.Status == models.DuelActive {
		state := FromDuel(row)
		if state.Pending != [2]*string{nil, nil} {
			t.Errorf("pending after the timeout = %v, want cleared", state.Pending)
		}
		if state.Missed != [2]int{0, 1} {
			t.Errorf("missed = %v, want [0 1]", state.Missed)
		}
	}
}

// TestQuitRewards: a duel given up in its first turns pays nobody, and one
// given up later pays the winner only, leaving the quitter's card and daily
// counter alone.
func TestQuitRewards(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()

	// play resolves n turns with each side's first legal move and reports
	// whether the duel is still running.
	play := func(t *testing.T, d *models.Duel, a, b *models.Player, n int) bool {
		t.Helper()
		for range n {
			row, err := db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if row.Status != models.DuelActive {
				return false
			}
			fight, err := e.Fight(row)
			if err != nil {
				t.Fatal(err)
			}
			for i, p := range []*models.Player{a, b} {
				if _, err := e.Pick(ctx, d.ID, p.ID, ChoiceString(fight.Choices(duel.Side(i))[0])); err != nil {
					t.Fatal(err)
				}
			}
		}
		return true
	}
	start := func(t *testing.T) (*models.Duel, *models.Player, *models.Player) {
		t.Helper()
		a, b := duelist(t, db), duelist(t, db)
		d, err := e.CreateChallenge(ctx, a, b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Accept(ctx, d.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		return d, a, b
	}
	// state is a player's liens, their card's progress (level and XP as one
	// comparable pair) and today's rewarded duels.
	type progress struct{ level, xp int64 }
	state := func(t *testing.T, p *models.Player) (liens int64, card progress, rewarded int) {
		t.Helper()
		row, err := db.LoadPlayer(ctx, snowflake.MustParse(p.ID), models.WithSelectedCard)
		if err != nil {
			t.Fatal(err)
		}
		limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, p.ID)).First(ctx)
		if err == nil {
			rewarded = limits.DuelsRewardedToday
		} else if !models.IsNotFound(err) {
			t.Fatal(err)
		}
		return row.Liens, progress{row.SelectedCard.Level, row.SelectedCard.ExperiencePoints}, rewarded
	}

	t.Run("early forfeit pays nobody", func(t *testing.T) {
		d, a, b := start(t)
		play(t, d, a, b, 1)
		aLiens, aXP, _ := state(t, a)
		bLiens, bXP, _ := state(t, b)
		_, notes, err := e.Forfeit(ctx, d.ID, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) != 1 || notes[0] != quitTooEarlyNote {
			t.Errorf("notes = %q, want the too early note", notes)
		}
		if l, x, _ := state(t, a); l != aLiens || x != aXP {
			t.Error("the quitter was paid")
		}
		if l, x, _ := state(t, b); l != bLiens || x != bXP {
			t.Error("the winner of an early forfeit was paid")
		}
	})

	t.Run("late forfeit pays the winner only", func(t *testing.T) {
		d, a, b := start(t)
		if !play(t, d, a, b, minTurnsForQuitRewards) {
			t.Skip("the duel ended by knockout before the forfeit")
		}
		aLiens, aXP, _ := state(t, a)
		bLiens, bXP, _ := state(t, b)
		if _, _, err := e.Forfeit(ctx, d.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		if l, x, n := state(t, a); l != aLiens || x != aXP || n != 0 {
			t.Errorf("the quitter: liens %d->%d, card %v->%v, rewarded today %d", aLiens, l, aXP, x, n)
		}
		gained := func(before, after progress) bool {
			return after.level > before.level || (after.level == before.level && after.xp > before.xp)
		}
		if l, x, n := state(t, b); l <= bLiens || !gained(bXP, x) || n != 1 {
			t.Errorf("the winner: liens %d->%d, card %v->%v, rewarded today %d", bLiens, l, bXP, x, n)
		}

		// Neither player had a limits row: the one the reward creates comes
		// with the day's dungeon runs.
		limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, b.ID)).Single(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if limits.DungeonsLeft != models.MaxDungeons {
			t.Errorf("the winner has %d dungeon runs left, want %d", limits.DungeonsLeft, models.MaxDungeons)
		}
	})
}

// TestMissedTurnsFinishTheDuel: a duel lost to two missed turns in a row is
// stored as finished, so both players are free again and the end screen shows.
func TestMissedTurnsFinishTheDuel(t *testing.T) {
	e, db := testEngine(t)
	ctx := t.Context()
	a, b := duelist(t, db), duelist(t, db)

	d, err := e.CreateChallenge(ctx, a, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Accept(ctx, d.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	load := func() *models.Duel {
		t.Helper()
		row, err := db.Duels.Where(ant.Eq(&models.Duels.ID, d.ID)).Single(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}

	// a plays every turn, b none.
	for turn := 1; turn <= 2; turn++ {
		fight, err := e.Fight(load())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Pick(ctx, d.ID, a.ID, ChoiceString(fight.Choices(duel.SideA)[0])); err != nil {
			t.Fatal(err)
		}
		if err := e.TurnTimeout(ctx, d.ID, turn); err != nil {
			t.Fatal(err)
		}
	}

	row := load()
	if row.Status != models.DuelFinished || row.WinnerID == nil || *row.WinnerID != a.ID {
		t.Fatalf("after two missed turns: status %q, winner %v; want finished, won by a", row.Status, row.WinnerID)
	}
	if open, err := e.OpenDuel(ctx, b.ID); err != nil || open != nil {
		t.Errorf("open duel after the end = %v, %v; want none", open, err)
	}
	if got := e.PayoutOf(d.ID, 0).Notes; len(got) != 1 || got[0] != quitTooEarlyNote {
		t.Errorf("payout notes = %q, want the too early note", got)
	}
}
