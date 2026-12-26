package live

import (
	"encoding/json"
	"errors"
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
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// dbDuelist makes a player with a selected card of the given type.
func dbDuelist(t *testing.T, db *models.DB, cardType, name string) *models.Player {
	t.Helper()
	ctx := t.Context()

	ct := &models.CardType{ID: cardType, Name: name, SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, ct, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	id := snowflake.New(time.Now())
	p := models.NewPlayer(id.String(), "duel-source-db-test")
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}
	card := &models.Card{
		PlayerID: p.ID, CardType: cardType, Available: true, Level: 10, IndividualValue: 50,
		Metadata: models.CardMetadata{Location: "inventory"}, OwnedAt: time.Now(),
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

// withoutMoves collects every string of a decoded message outside the
// static `moves` lists.
func withoutMoves(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if k == "moves" {
				continue
			}
			*out = append(*out, k)
			withoutMoves(child, out)
		}
	case []any:
		for _, child := range x {
			withoutMoves(child, out)
		}
	case string:
		*out = append(*out, x)
	}
}

type dbState struct {
	Locked  [2]bool `json:"locked"`
	Side    int     `json:"side"`
	Turn    int     `json:"turn"`
	Choices []struct {
		ID    string `json:"id"`
		Legal bool   `json:"legal"`
	} `json:"choices"`
}

func (s dbState) firstLegal(t *testing.T) string {
	t.Helper()
	for _, c := range s.Choices {
		if c.Legal {
			return c.ID
		}
	}
	t.Fatal("no legal choice")
	return ""
}

// TestEngineSourceDuel drives the adapter over a real duel: Find, Side,
// Messages for both fighters and a spectator, and Pick through a
// resolution, checking the opponent's pending pick never reaches the
// other viewers. The fighters play different cards so a move id belongs to
// one side only.
func TestEngineSourceDuel(t *testing.T) {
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
	e, err := duels.NewEngine(duels.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, Jobs: jc, DuelLib: lib})
	if err != nil {
		t.Fatal(err)
	}
	src := NewDuelSource(e)

	a := dbDuelist(t, db, "ruby", "Ruby Rose")
	b := dbDuelist(t, db, "weiss-schnee", "Weiss Schnee")
	spectator := snowflake.New(time.Now()).String()

	d, err := e.CreateChallenge(ctx, a, b)
	if err != nil {
		t.Fatal(err)
	}

	// A pending duel is not shown, by id or as the player's open duel.
	if _, err := src.Find(ctx, a.ID, d.ID.String()); !errors.Is(err, ErrNoDuel) {
		t.Fatalf("Find of a pending duel = %v, want ErrNoDuel", err)
	}
	if _, err := src.Find(ctx, a.ID, ""); !errors.Is(err, ErrNoDuel) {
		t.Fatalf("Find of a pending open duel = %v, want ErrNoDuel", err)
	}
	if _, err := e.Accept(ctx, d.ID, b.ID); err != nil {
		t.Fatal(err)
	}

	for _, duelID := range []string{d.ID.String(), ""} {
		id, err := src.Find(ctx, a.ID, duelID)
		if err != nil || id != d.ID {
			t.Fatalf("Find(%q) = %v, %v; want %v", duelID, id, err, d.ID)
		}
	}
	if _, err := src.Find(ctx, a.ID, "not-a-uuid"); !errors.Is(err, ErrNoDuel) {
		t.Fatalf("Find of garbage = %v, want ErrNoDuel", err)
	}

	for viewer, want := range map[string]int{a.ID: 0, b.ID: 1, spectator: -1} {
		if side, err := src.Side(ctx, d.ID, viewer); err != nil || side != want {
			t.Fatalf("Side(%s) = %d, %v; want %d", viewer, side, err, want)
		}
	}

	read := func(viewer string) (dbState, []byte, []byte, []byte) {
		t.Helper()
		raw, turn, end, err := src.Messages(ctx, d.ID, viewer, 1)
		if err != nil {
			t.Fatal(err)
		}
		var st dbState
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatal(err)
		}
		return st, raw, turn, end
	}

	stA, _, turn, end := read(a.ID)
	stB, _, _, _ := read(b.ID)
	stS, _, _, _ := read(spectator)
	if turn != nil || end != nil {
		t.Fatal("a fresh duel has no turn and no end")
	}
	if stA.Side != 0 || stB.Side != 1 || stS.Side != -1 {
		t.Fatalf("sides in the state: %d %d %d", stA.Side, stB.Side, stS.Side)
	}
	if len(stA.Choices) == 0 || len(stB.Choices) == 0 || len(stS.Choices) != 0 {
		t.Fatalf("choices: a %d, b %d, spectator %d", len(stA.Choices), len(stB.Choices), len(stS.Choices))
	}

	versionBefore, err := src.Version(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	pickA := stA.firstLegal(t)
	if err := src.Pick(ctx, d.ID, a.ID, pickA); err != nil {
		t.Fatal(err)
	}
	if v, _ := src.Version(ctx, d.ID); v == versionBefore {
		t.Fatal("the version did not move after a pick")
	}
	if err := src.Pick(ctx, d.ID, a.ID, pickA); err == nil {
		t.Fatal("a second pick of the same fighter was accepted")
	}

	// b and the spectator see that a is locked, never what a played.
	for _, viewer := range []string{b.ID, spectator} {
		st, raw, _, _ := read(viewer)
		if !st.Locked[0] || st.Locked[1] {
			t.Fatalf("locked flags for %s = %v, want [true false]", viewer, st.Locked)
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatal(err)
		}
		var seen []string
		withoutMoves(generic, &seen)
		for _, s := range seen {
			if s == pickA {
				t.Fatalf("the opponent's pending pick %q leaked into %s's state: %s", pickA, viewer, raw)
			}
		}
	}

	// b picks: the turn resolves and everyone gets turn 1.
	stB, _, _, _ = read(b.ID)
	if err := src.Pick(ctx, d.ID, b.ID, stB.firstLegal(t)); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{a.ID, b.ID, spectator} {
		st, _, turn, _ := read(viewer)
		if turn == nil {
			t.Fatalf("no turn message for %s after the resolution", viewer)
		}
		if n, ok := turnNumber(turn); !ok || n != 1 {
			t.Fatalf("turn number for %s = %d, %v; want 1", viewer, n, ok)
		}
		if st.Locked[0] || st.Locked[1] {
			t.Fatalf("locked flags for %s after the resolution = %v", viewer, st.Locked)
		}
	}
}
