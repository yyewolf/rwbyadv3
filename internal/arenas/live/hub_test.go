package live

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// memStore answers the hub from maps: one session per player, a Ruby
// fighter for everyone, and a set of players stripped of their card.
type memStore struct {
	mu       sync.Mutex
	sessions map[string]string
	noCard   map[string]bool
}

func newMemStore() *memStore {
	return &memStore{sessions: map[string]string{}, noCard: map[string]bool{}}
}

func (s *memStore) addPlayer(session, playerID, cardID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session] = playerID
	s.noCard[playerID] = false
}

func (s *memStore) removeCard(playerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noCard[playerID] = true
}

func (s *memStore) SessionPlayer(ctx context.Context, sessionID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	playerID, ok := s.sessions[sessionID]
	if !ok {
		return "", ErrBadSession
	}
	return playerID, nil
}

func (s *memStore) Fighter(ctx context.Context, playerID string) (Fighter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noCard[playerID] {
		return Fighter{}, ErrNoSelectedCard
	}
	return fighter(playerID, "ruby"), nil
}

// hubTest is a hub with its in-memory store served over httptest.
type hubTest struct {
	hub    *Hub
	store  *memStore
	server *httptest.Server
}

// newHubServer builds a hub on its own mux. IdleStop defaults to the
// production 60 s; pass HubOptions{IdleStop: …} to shrink it.
func newHubServer(t *testing.T, opts HubOptions) *hubTest {
	t.Helper()
	loadCards(t)

	store := newMemStore()
	hub := NewHub(store, opts)

	mux := http.NewServeMux()
	mux.Handle("GET /apis/arena/ws", hub.Handler())
	srv := httptest.NewServer(mux)
	t.Cleanup(hub.Stop)
	t.Cleanup(srv.Close)

	return &hubTest{hub: hub, store: store, server: srv}
}

func (ht *hubTest) wsURL(room, session string) string {
	return "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?room=" + room + "&session=" + session
}

func (ht *hubTest) dial(t *testing.T, room, session string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.wsURL(room, session), nil)
	if err != nil {
		t.Fatalf("dial room %s: %v", room, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

type hubWelcome struct {
	T      string `json:"t"`
	V      int    `json:"v"`
	ID     int    `json:"id"`
	Roster []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"roster"`
}

// readWelcome reads the connection's first message, which must be a
// protocol version 1 welcome.
func readWelcome(t *testing.T, conn *websocket.Conn) hubWelcome {
	t.Helper()
	var w hubWelcome
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := conn.ReadJSON(&w); err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	if w.T != "welcome" {
		t.Fatalf("first message is %q, want welcome", w.T)
	}
	if w.V != 1 {
		t.Fatalf("welcome protocol version %d, want 1", w.V)
	}
	return w
}

type hubSnap struct {
	T  string `json:"t"`
	Ps []struct {
		ID int `json:"id"`
	} `json:"p"`
}

func snapIDs(s hubSnap) []int {
	ids := make([]int, 0, len(s.Ps))
	for _, p := range s.Ps {
		ids = append(ids, p.ID)
	}
	return ids
}

func hasID(s hubSnap, id int) bool {
	for _, p := range s.Ps {
		if p.ID == id {
			return true
		}
	}
	return false
}

// readSnapshot reads messages until a snapshot arrives, skipping the
// roster broadcasts in between.
func readSnapshot(t *testing.T, conn *websocket.Conn) hubSnap {
	t.Helper()
	for {
		var s hubSnap
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err := conn.ReadJSON(&s); err != nil {
			t.Fatalf("read snapshot: %v", err)
		}
		if s.T == "s" {
			return s
		}
	}
}

// readClose reads messages until the socket closes, returning the close
// code and reason the server sent. Messages already buffered before the
// close are skipped.
func readClose(t *testing.T, conn *websocket.Conn) *websocket.CloseError {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn.SetReadDeadline(deadline)
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		var ce *websocket.CloseError
		if !errors.As(err, &ce) {
			t.Fatalf("expected a close frame, got %v", err)
		}
		return ce
	}
}

func roomCount(h *Hub) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

func TestTwoPlayersShareARoom(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addPlayer("s2", "b", "ruby")

	c1 := ht.dial(t, "room", "s1")
	w1 := readWelcome(t, c1)
	if len(w1.Roster) != 1 {
		t.Errorf("first player's roster has %d entries, want 1", len(w1.Roster))
	}

	c2 := ht.dial(t, "room", "s2")
	w2 := readWelcome(t, c2)
	if len(w2.Roster) != 2 {
		t.Errorf("second player's roster has %d entries, want 2", len(w2.Roster))
	}
	if w1.ID == w2.ID {
		t.Errorf("both players got wire id %d", w1.ID)
	}

	// Each player sees both in the snapshots that follow the second join.
	share := func(t *testing.T, conn *websocket.Conn) {
		t.Helper()
		seen := false
		for i := 0; i < 20 && !seen; i++ {
			s := readSnapshot(t, conn)
			seen = hasID(s, w1.ID) && hasID(s, w2.ID)
		}
		if !seen {
			t.Fatalf("no snapshot contained both players %d and %d", w1.ID, w2.ID)
		}
		for i := 0; i < 3; i++ {
			s := readSnapshot(t, conn)
			if len(s.Ps) != 2 || !hasID(s, w1.ID) || !hasID(s, w2.ID) {
				t.Errorf("snapshot %d has players %v, want exactly %d and %d", i, snapIDs(s), w1.ID, w2.ID)
			}
		}
	}
	share(t, c1)
	share(t, c2)
}

func TestRoomsAreSeparate(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addPlayer("s2", "b", "ruby")

	c1 := ht.dial(t, "room-a", "s1")
	c2 := ht.dial(t, "room-b", "s2")
	w1 := readWelcome(t, c1)
	w2 := readWelcome(t, c2)
	if len(w1.Roster) != 1 || w1.Roster[0].Name != "a" {
		t.Errorf("room a's roster is %+v, want only a", w1.Roster)
	}
	if len(w2.Roster) != 1 || w2.Roster[0].Name != "b" {
		t.Errorf("room b's roster is %+v, want only b", w2.Roster)
	}

	// Each room's snapshots contain exactly one player: their own.
	for i := 0; i < 5; i++ {
		s := readSnapshot(t, c1)
		if len(s.Ps) != 1 || s.Ps[0].ID != w1.ID {
			t.Errorf("room a snapshot %d has players %v, want only %d", i, snapIDs(s), w1.ID)
		}
		s = readSnapshot(t, c2)
		if len(s.Ps) != 1 || s.Ps[0].ID != w2.ID {
			t.Errorf("room b snapshot %d has players %v, want only %d", i, snapIDs(s), w2.ID)
		}
	}
}

func TestSecondConnectionReplacesFirst(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")

	c1 := ht.dial(t, "room", "s1")
	w1 := readWelcome(t, c1)

	// The same player dials again: the newer socket takes over.
	c2 := ht.dial(t, "room", "s1")
	w2 := readWelcome(t, c2)
	if w2.ID != w1.ID {
		t.Errorf("the replacing connection got wire id %d, want %d: the fight must not duplicate the player", w2.ID, w1.ID)
	}
	if len(w2.Roster) != 1 {
		t.Errorf("roster after the replacement has %d entries, want 1", len(w2.Roster))
	}

	ce := readClose(t, c1)
	if ce.Code != 4001 {
		t.Errorf("first socket closed with %d (%s), want 4001", ce.Code, ce.Text)
	}

	// The fight still has the one player, not two.
	for i := 0; i < 3; i++ {
		s := readSnapshot(t, c2)
		if len(s.Ps) != 1 {
			t.Errorf("snapshot %d has %d players (%v), want 1", i, len(s.Ps), snapIDs(s))
		}
	}
}

func TestNoSelectedCardRefused(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.removeCard("a")

	c := ht.dial(t, "room", "s1")
	ce := readClose(t, c)
	if ce.Code != 4003 || ce.Text != "no_card" {
		t.Errorf("closed with %d (%s), want 4003 no_card", ce.Code, ce.Text)
	}
}

func TestBadSessionRefused(t *testing.T) {
	ht := newHubServer(t, HubOptions{})

	c := ht.dial(t, "room", "not-a-session")
	ce := readClose(t, c)
	if ce.Code != 4004 {
		t.Errorf("closed with %d (%s), want 4004", ce.Code, ce.Text)
	}
}

func TestIdleRoomStops(t *testing.T) {
	ht := newHubServer(t, HubOptions{IdleStop: 50 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")

	c := ht.dial(t, "room", "s1")
	readWelcome(t, c)

	// The last client leaves: the room's goroutine exits and the hub
	// forgets the room.
	c.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if roomCount(ht.hub) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("room still running %v after the last client left", time.Since(deadline))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestDBStoreFighterAndSession exercises the real store over a disposable
// Postgres: sessions resolve to their player, the fighter carries the
// selected card's row, a cardless player is refused, and expired or unknown
// sessions are refused.
func TestDBStoreFighterAndSession(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	loadCards(t)
	store := NewDBStore(db)

	if _, err := store.SessionPlayer(ctx, "no-such-session"); !errors.Is(err, ErrBadSession) {
		t.Fatalf("unknown session: got %v, want ErrBadSession", err)
	}

	// A player with a selected card, like /begin then /select create.
	if _, err := db.Players.Upsert(ctx, models.NewPlayer("77", "storeplayer"), ant.OnConflict(&models.Players.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CardTypes.Upsert(ctx, &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	card := &models.Card{
		PlayerID:        "77",
		CardType:        "ruby",
		Available:       true,
		Level:           10,
		IndividualValue: 50,
		Rarity:          2,
		Buffs:           1,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, "77", ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}

	session, err := websession.CreateSession(ctx, db, "77")
	if err != nil {
		t.Fatal(err)
	}
	playerID, err := store.SessionPlayer(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if playerID != "77" {
		t.Errorf("session resolved to player %q, want 77", playerID)
	}

	f, err := store.Fighter(ctx, playerID)
	if err != nil {
		t.Fatal(err)
	}
	if f.PlayerID != "77" || f.Name != "storeplayer" {
		t.Errorf("fighter identity %q/%q, want 77/storeplayer", f.PlayerID, f.Name)
	}
	if f.Card != cards.Cards["ruby"] {
		t.Errorf("fighter card %v, want the ruby definition", f.Card)
	}
	if f.Level != 10 || f.IV != 50 || f.Rarity != 2 || f.Buffs != 1 {
		t.Errorf("fighter stats level %d iv %v rarity %d buffs %d, want 10/50/2/1", f.Level, f.IV, f.Rarity, f.Buffs)
	}

	// A player without a selected card is refused.
	if _, err := db.Players.Upsert(ctx, models.NewPlayer("78", "cardless"), ant.OnConflict(&models.Players.ID)); err != nil {
		t.Fatal(err)
	}
	session2, err := websession.CreateSession(ctx, db, "78")
	if err != nil {
		t.Fatal(err)
	}
	playerID2, err := store.SessionPlayer(ctx, session2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Fighter(ctx, playerID2); !errors.Is(err, ErrNoSelectedCard) {
		t.Fatalf("cardless player: got %v, want ErrNoSelectedCard", err)
	}

	// An expired session is refused, like an unknown one. Upserted so reruns
	// against the same database stay idempotent.
	if _, err := db.Cookies.Upsert(ctx, &models.Cookie{ID: "expired-session", PlayerID: "77", ExpiresAt: time.Now().Add(-time.Hour)}, ant.OnConflict(&models.Cookies.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SessionPlayer(ctx, "expired-session"); !errors.Is(err, ErrBadSession) {
		t.Fatalf("expired session: got %v, want ErrBadSession", err)
	}
}
