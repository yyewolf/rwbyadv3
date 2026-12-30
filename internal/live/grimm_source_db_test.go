package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// grimmTestEngine builds the pve engine over a disposable database, like
// the pve package's own tests do. The job client queues without running, so
// the scheduled deadline jobs pile up harmlessly.
func grimmTestEngine(t *testing.T) (*pve.Engine, *models.DB) {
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

	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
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

	e, err := pve.NewEngine(pve.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, Jobs: jc, DuelLib: lib})
	if err != nil {
		t.Fatal(err)
	}
	return e, db
}

type grimmFighter struct {
	Card string `json:"card"`
	Name string `json:"name"`
}

type grimmChoice struct {
	ID    string `json:"id"`
	Legal bool   `json:"legal"`
}

type grimmStateMsg struct {
	T        string         `json:"t"`
	Status   string         `json:"status"`
	Side     int            `json:"side"`
	Turn     int            `json:"turn"`
	Watching int            `json:"watching"`
	Locked   [2]bool        `json:"locked"`
	Fighters []grimmFighter `json:"fighters"`
	Choices  []grimmChoice  `json:"choices"`
}

// firstLegalChoice is the first move the player can play right now, the
// same move the timeout worker would play for them.
func firstLegalChoice(t *testing.T, choices []grimmChoice) string {
	t.Helper()
	for _, c := range choices {
		if c.Legal {
			return c.ID
		}
	}
	t.Fatal("no legal choice")
	return ""
}

// TestGrimmSourceSoloFight drives the grimm adapter over a real solo fight:
// finding it, the player's view of it, picks through to the end, the end
// screen's winner and notes, and the friendly refusal a pick after the end
// gets.
func TestGrimmSourceSoloFight(t *testing.T) {
	e, db := grimmTestEngine(t)
	src := NewGrimmSource(e)
	ctx := t.Context()

	a := dbDuelist(t, db, "ruby", "Ruby Rose")

	// No fight yet: Find refuses and the daily rewards are untouched.
	if _, err := src.Find(ctx, a.ID, ""); !errors.Is(err, ErrNoDuel) {
		t.Fatalf("Find without a fight = %v, want ErrNoDuel", err)
	}
	left, err := src.RewardsLeft(ctx, a.ID)
	if err != nil || left != pve.MaxRewardsPerDay {
		t.Fatalf("RewardsLeft = %d, %v; want %d", left, err, pve.MaxRewardsPerDay)
	}

	f, resumed, err := e.StartSolo(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed {
		t.Fatal("StartSolo resumed a fight that did not exist")
	}

	// Find answers with the fight, whatever duelID the socket carried.
	for _, duelID := range []string{"", "not-a-uuid", f.ID.String()} {
		id, err := src.Find(ctx, a.ID, duelID)
		if err != nil || id != f.ID {
			t.Fatalf("Find(%q) = %v, %v; want %v", duelID, id, err, f.ID)
		}
	}
	if side, err := src.Side(ctx, f.ID, a.ID); err != nil || side != 0 {
		t.Fatalf("Side(player) = %d, %v; want 0", side, err)
	}
	if side, err := src.Side(ctx, f.ID, "someone-else"); err != nil || side != -1 {
		t.Fatalf("Side(other) = %d, %v; want -1", side, err)
	}

	read := func() (grimmStateMsg, []byte, []byte) {
		t.Helper()
		state, turn, end, err := src.Messages(ctx, f.ID, a.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		var st grimmStateMsg
		if err := json.Unmarshal(state, &st); err != nil {
			t.Fatal(err)
		}
		return st, turn, end
	}

	st, turn, end := read()
	if turn != nil || end != nil {
		t.Fatal("a fresh fight has no turn and no end")
	}
	if st.Side != 0 || st.Status != "active" || st.Turn != 1 {
		t.Fatalf("state = side %d status %q turn %d, want 0/active/1", st.Side, st.Status, st.Turn)
	}
	if st.Locked != [2]bool{} {
		t.Fatalf("locked = %v, want [false false]: nothing is ever pending in a grimm fight", st.Locked)
	}
	if st.Watching != 0 {
		t.Fatalf("watching = %d, want 0", st.Watching)
	}
	if len(st.Choices) == 0 {
		t.Fatal("the player's state carries no choices")
	}
	if len(st.Fighters) != 2 {
		t.Fatalf("%d fighters, want 2", len(st.Fighters))
	}
	grimmDef := cards.Cards[st.Fighters[1].Card]
	if grimmDef == nil || grimmDef.Type != cards.CardTypeGrimm {
		t.Fatalf("fighters[1].card = %q, want a grimm card", st.Fighters[1].Card)
	}

	// The version is the row's fingerprint: turns played, status, misses.
	v0, err := src.Version(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v0 != "0:active:0" {
		t.Fatalf("version = %q, want 0:active:0", v0)
	}

	picks := 0
	for {
		row, err := e.Load(ctx, f.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Status == models.PveFinished {
			break
		}
		if picks >= 60 {
			t.Fatal("the fight never finished within 60 picks")
		}
		st, _, _ = read()
		if err := src.Pick(ctx, f.ID, a.ID, firstLegalChoice(t, st.Choices)); err != nil {
			t.Fatalf("pick %d: %v", picks+1, err)
		}
		picks++
		if picks == 1 {
			if v1, err := src.Version(ctx, f.ID); err != nil || v1 == v0 {
				t.Fatalf("version after the first pick = %q, %v; want a move from %q", v1, err, v0)
			}
		}
	}

	row, err := e.Load(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Result == nil {
		t.Fatal("the finished fight carries no result")
	}
	if v, err := src.Version(ctx, f.ID); err != nil || v != fmt.Sprintf("%d:finished:%d", picks, row.Missed) {
		t.Fatalf("version = %q, %v; want %d resolved turns, finished, %d missed", v, err, picks, row.Missed)
	}

	// The end screen matches the row: reason, winner, rewards on a paid
	// win. Reading again is what a reconnect inside the end screen does.
	st, turn, end = read()
	if end == nil {
		t.Fatal("a finished fight has an end screen")
	}
	if turn == nil {
		t.Fatal("a finished fight has turns to replay")
	}
	if st.Status != "finished" {
		t.Fatalf("status = %q, want finished", st.Status)
	}
	var em grimmEndMsg
	if err := json.Unmarshal(end, &em); err != nil {
		t.Fatal(err)
	}
	if em.Reason != string(*row.Result) {
		t.Fatalf("end reason = %q, want %q", em.Reason, string(*row.Result))
	}
	if want := grimmWinner(*row.Result); em.Winner != want {
		t.Fatalf("end winner = %d, want %d (%s)", em.Winner, want, *row.Result)
	}
	if *row.Result == models.PveResultWin && len(em.Rewards) == 0 {
		t.Fatal("a rewarded win carries no rewards")
	}

	// A pick after the end answers the friendly refusal, not an engine
	// error, and fleeing the ended fight is a no-op.
	pickErr := src.Pick(ctx, f.ID, a.ID, "dash")
	if pickErr == nil || pickErr.Error() != "This fight is over." {
		t.Fatalf("pick after the end = %v, want the friendly refusal", pickErr)
	}
	if err := src.Flee(ctx, f.ID, a.ID); err != nil {
		t.Fatalf("flee after the end = %v, want nil", err)
	}

	// A rewarded win counted against the daily cap.
	left, err = src.RewardsLeft(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if *row.Result == models.PveResultWin && left != pve.MaxRewardsPerDay-1 {
		t.Fatalf("RewardsLeft after a rewarded win = %d, want %d", left, pve.MaxRewardsPerDay-1)
	}
}
