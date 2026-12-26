package activity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// withGrimm builds the shared PvE engine over the handler's deps, the way
// the bot does at startup, so the grimm endpoints can start fights.
func withGrimm(t *testing.T) Option {
	t.Helper()
	loadCards(t)
	lib, err := duel.NewLibrary(cards.Cards, duel.DefaultRules())
	if err != nil {
		t.Fatalf("compile library: %v", err)
	}
	return func(h *Handler) {
		h.deps.DuelLib = lib
		e, err := pve.NewEngine(pve.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: h.deps.DB, Jobs: h.deps.Jobs, DuelLib: lib})
		if err != nil {
			t.Errorf("build the pve engine: %v", err)
		}
		h.grimm = e
	}
}

// grimmPlayer is a dev-mode server with the PvE engine built and a fresh
// player logged in: a new id per test keeps reruns on the shared database
// apart.
func grimmPlayer(t *testing.T) (*httptest.Server, *models.DB, string, string) {
	t.Helper()

	id := snowflake.New(time.Now()).String()
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: id}, withGrimm(t))
	makePlayer(t, db, id, "grimmfan")
	// The fights outlive the player's other rows in the shared database:
	// take them back out before makePlayer's cleanup drops the player.
	t.Cleanup(func() {
		_, _ = db.PveFights.Where(ant.Eq(&models.PveFights.PlayerID, id)).Delete(context.Background())
	})
	session, err := websession.CreateSession(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	return srv, db, id, session
}

// postGrimm starts a fight from Home and returns the raw answer.
func postGrimm(t *testing.T, srv *httptest.Server, session string) (*http.Response, []byte) {
	t.Helper()
	return callAs(t, srv, http.MethodPost, "/apis/activity/grimm?instance=dev", session, `{}`)
}

// TestStartGrimm: the Home action starts a solo fight against a random
// Grimm, and the id it answers is the player's open one.
func TestStartGrimm(t *testing.T) {
	srv, db, id, session := grimmPlayer(t)
	giveSelectedCard(t, db, id)

	resp, body := postGrimm(t, srv, session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		ID      string `json:"id"`
		Resumed bool   `json:"resumed"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a start response: %s", body)
	}
	if out.ID == "" {
		t.Fatal("no fight id in the response")
	}
	if out.Resumed {
		t.Error("the first start answered resumed")
	}

	engine, err := pve.NewEngine(pve.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: db, DuelLib: &duel.Library{}})
	if err != nil {
		t.Fatal(err)
	}
	open, err := engine.OpenSolo(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if open == nil || open.ID.String() != out.ID {
		t.Fatalf("open fight = %+v, want %s", open, out.ID)
	}
}

// TestStartGrimmResumes: starting again while a fight is going answers the
// same fight as resumed, like /grimm fight does.
func TestStartGrimmResumes(t *testing.T) {
	srv, db, id, session := grimmPlayer(t)
	giveSelectedCard(t, db, id)

	resp, body := postGrimm(t, srv, session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first start: got %d %s", resp.StatusCode, body)
	}
	var first struct {
		ID      string `json:"id"`
		Resumed bool   `json:"resumed"`
	}
	if err := json.Unmarshal(body, &first); err != nil {
		t.Fatalf("not a start response: %s", body)
	}

	resp, body = postGrimm(t, srv, session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second start: got %d %s", resp.StatusCode, body)
	}
	var again struct {
		ID      string `json:"id"`
		Resumed bool   `json:"resumed"`
	}
	if err := json.Unmarshal(body, &again); err != nil {
		t.Fatalf("not a start response: %s", body)
	}
	if again.ID != first.ID || !again.Resumed {
		t.Fatalf("second start = %+v, want a resume of %s", again, first.ID)
	}
}

// TestStartGrimmNoCard: without a selected card the start is refused with
// the same sentence the other refusals use.
func TestStartGrimmNoCard(t *testing.T) {
	srv, _, _, session := grimmPlayer(t)

	resp, body := postGrimm(t, srv, session)
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "Pick a card first: a fight uses your selected card." {
		t.Fatalf("no card: got %d %s", resp.StatusCode, body)
	}
}
