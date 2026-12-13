package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/yyewolf/rwbyadv3/internal/arenas/live"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

func TestParseModulesDefault(t *testing.T) {
	m, err := ParseModules("bot,web,game")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{ModuleBot, ModuleWeb, ModuleGame} {
		if !m.Has(name) {
			t.Errorf("module %s is not enabled", name)
		}
	}
}

func TestParseModulesGameOnly(t *testing.T) {
	m, err := ParseModules("game")
	if err != nil {
		t.Fatal(err)
	}
	if !m.Has(ModuleGame) {
		t.Error("module game is not enabled")
	}
	for _, name := range []string{ModuleBot, ModuleWeb} {
		if m.Has(name) {
			t.Errorf("module %s should not be enabled", name)
		}
	}
}

func TestParseModulesUnknown(t *testing.T) {
	_, err := ParseModules("bot,nope")
	if err == nil {
		t.Fatal("an unknown module was accepted")
	}
	if !strings.Contains(err.Error(), "nope") {
		t.Errorf("error %q does not name the unknown module", err)
	}
}

func TestParseModulesEmpty(t *testing.T) {
	if _, err := ParseModules(""); err == nil {
		t.Fatal("an empty module list was accepted")
	}
}

// gameStore answers every session with the same player, who fights with
// ruby: enough for the standalone server's websocket to open a room.
type gameStore struct{}

func (gameStore) SessionPlayer(context.Context, string) (string, error) {
	return "42", nil
}

func (gameStore) Fighter(_ context.Context, playerID string) (live.Fighter, error) {
	return live.Fighter{PlayerID: playerID, Name: playerID, Card: cards.Cards["ruby"], Level: 20, IV: 70, Rarity: 2}, nil
}

// TestStandaloneServesArena serves the standalone game server over
// httptest: its health check answers, and the arena websocket upgrades and
// greets a player, like it does behind the web app. A dev-mode config with
// no public key lets the request through, as a local browser would be.
func TestStandaloneServesArena(t *testing.T) {
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	cards.Cards = cs

	hub := live.NewHub(gameStore{}, live.HubOptions{})
	t.Cleanup(hub.Stop)

	srv := live.NewStandaloneServer("127.0.0.1:0", hub, &env.Config{Mode: values.Dev})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /healthz: got %d, want 200", resp.StatusCode)
	}

	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/apis/arena/ws?room=standalone&session=s1"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("the arena websocket did not upgrade: %v", err)
	}
	defer conn.Close()

	var w struct {
		T string `json:"t"`
		V int    `json:"v"`
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := conn.ReadJSON(&w); err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	if w.T != "welcome" || w.V != 1 {
		t.Errorf("first message is %q v%d, want welcome v1", w.T, w.V)
	}
}
