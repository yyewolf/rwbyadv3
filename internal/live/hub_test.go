package live

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"uuid"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// memStore answers the hub from maps: one session per player, a Ruby
// fighter for everyone, and a set of players stripped of their card. The
// arena side carries one fake instance map, at most one running arena, and
// records what the hub asked of it. The dungeon side carries at most one
// active run per player and records the saves and finishes too.
type memStore struct {
	mu       sync.Mutex
	sessions map[string]string
	noCard   map[string]bool

	instances  map[string]fakeInstance
	arenaGuild string
	arena      *arenas.ArenaState
	nextAt     *time.Time
	enterErr   error
	enters     []string
	flushRes   *arenas.FlushResult
	flushErr   error
	flushes    []flushCall
	names      map[string]string

	runs         map[string]*models.Dungeon // the player's active run
	left         map[string]int             // dungeons left per player
	saves        []saveCall
	finishCalls  []finishCall
	finishReward *dungeons.Reward
	finishFails  int           // how many FinishRun calls fail first
	slow         chan struct{} // SaveRun waits on it when set
}

// fakeInstance is one Activity instance: its guild and who is in it.
type fakeInstance struct {
	guildID string
	users   []string
}

// flushCall is one Flush the hub made.
type flushCall struct {
	arenaID uuid.UUID
	damage  map[string]int
	grow    int
}

func newMemStore() *memStore {
	return &memStore{
		sessions:  map[string]string{},
		noCard:    map[string]bool{},
		instances: map[string]fakeInstance{},
		runs:      map[string]*models.Dungeon{},
		left:      map[string]int{},
	}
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

func (s *memStore) addInstance(instanceID, guildID string, users ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instances[instanceID] = fakeInstance{guildID: guildID, users: users}
}

// setArena makes the store answer ActiveArena with the given arena for the
// given guild (nil, nil for none) and LoadArena with it too; nextAt is the
// cooldown hint the state endpoint shows.
func (s *memStore) setArena(guildID string, state *arenas.ArenaState, nextAt *time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.arenaGuild = guildID
	s.arena = state
	s.nextAt = nextAt
	if state != nil && s.flushRes == nil {
		s.flushRes = &arenas.FlushResult{Status: state.Status, MaxHealth: state.MaxHealth, DamageDealt: state.DamageDealt}
	}
}

func (s *memStore) setEnterErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enterErr = err
}

// setFlush fixes what the next Flush answers. res must be non-nil when err
// is, like the real store.
func (s *memStore) setFlush(res *arenas.FlushResult, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flushRes, s.flushErr = res, err
}

func (s *memStore) setNames(names map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = names
}

func (s *memStore) enterCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.enters...)
}

func (s *memStore) flushCalls() []flushCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]flushCall(nil), s.flushes...)
}

func (s *memStore) GuildOf(ctx context.Context, instanceID, playerID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inst, ok := s.instances[instanceID]
	if !ok {
		return "", ErrForeignInstance
	}
	for _, u := range inst.users {
		if u == playerID {
			return inst.guildID, nil
		}
	}
	return "", ErrForeignInstance
}

func (s *memStore) ActiveArena(ctx context.Context, guildID string) (*arenas.ArenaState, *time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.arena == nil || s.arenaGuild != guildID {
		return nil, s.nextAt, nil
	}
	return s.arena, s.nextAt, nil
}

func (s *memStore) Enter(ctx context.Context, arenaID uuid.UUID, playerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enters = append(s.enters, playerID)
	if s.enterErr != nil {
		return s.enterErr
	}
	return nil
}

func (s *memStore) Flush(ctx context.Context, arenaID uuid.UUID, damage map[string]int, grow int) (*arenas.FlushResult, error) {
	s.mu.Lock()
	s.flushes = append(s.flushes, flushCall{arenaID: arenaID, damage: damage, grow: grow})
	res, ferr := s.flushRes, s.flushErr
	s.mu.Unlock()
	if ferr != nil {
		return nil, ferr
	}
	return res, nil
}

func (s *memStore) LoadArena(ctx context.Context, arenaID uuid.UUID) (*arenas.ArenaState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.arena == nil {
		return nil, errors.New("memStore: no arena")
	}
	if s.arena.ID != arenaID {
		return nil, errors.New("memStore: unknown arena")
	}
	return s.arena, nil
}

func (s *memStore) PlayerNames(ctx context.Context, ids []string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		out[id] = s.names[id]
	}
	return out, nil
}

// setActiveRun makes the store answer ActiveRun with the player's run (nil
// clears it).
func (s *memStore) setActiveRun(playerID string, run *models.Dungeon) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run == nil {
		delete(s.runs, playerID)
		return
	}
	s.runs[playerID] = run
}

// setDungeonsLeft makes the store answer DungeonsLeft with the count.
func (s *memStore) setDungeonsLeft(playerID string, left int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.left[playerID] = left
}

// setFinishReward fixes what FinishRun answers.
func (s *memStore) setFinishReward(r *dungeons.Reward) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishReward = r
}

func (s *memStore) ActiveRun(ctx context.Context, playerID string) (*models.Dungeon, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[playerID], nil
}

func (s *memStore) RunFighter(ctx context.Context, run *models.Dungeon) (Fighter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noCard[run.PlayerID] {
		return Fighter{}, ErrNoSelectedCard
	}
	return fighter(run.PlayerID, "ruby"), nil
}

// saveCall is one SaveRun the hub made.
type saveCall struct {
	runID uuid.UUID
	st    RunState
}

// finishCall is one FinishRun the hub made.
type finishCall struct {
	runID uuid.UUID
	won   bool
	// lastSave is the run's state as last saved before the finish: the
	// payout reads the row, so it must hold the final tick's progress.
	lastSave *RunState
}

func (s *memStore) SaveRun(ctx context.Context, id uuid.UUID, st RunState) error {
	s.mu.Lock()
	slow := s.slow
	s.mu.Unlock()
	if slow != nil {
		<-slow
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves = append(s.saves, saveCall{runID: id, st: st})
	return nil
}

func (s *memStore) FinishRun(ctx context.Context, id uuid.UUID, won bool) (*dungeons.Reward, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finishFails > 0 {
		s.finishFails--
		return nil, errors.New("memStore: down")
	}
	fc := finishCall{runID: id, won: won}
	for i := len(s.saves) - 1; i >= 0; i-- {
		if s.saves[i].runID == id {
			st := s.saves[i].st
			fc.lastSave = &st
			break
		}
	}
	s.finishCalls = append(s.finishCalls, fc)
	if s.finishReward != nil {
		r := *s.finishReward
		r.Won = won
		return &r, nil
	}
	return nil, nil
}

func (s *memStore) DungeonsLeft(ctx context.Context, playerID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.left[playerID], nil
}

func (s *memStore) saveCalls() []saveCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]saveCall(nil), s.saves...)
}

func (s *memStore) finishCallsMade() []finishCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]finishCall(nil), s.finishCalls...)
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
	mux.Handle("GET /apis/arena/state", hub.StateHandler())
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

// arenaState builds a running arena for a guild: a beowolf at the arenas'
// boss level, the base pool, no damage yet.
func arenaState() *arenas.ArenaState {
	return &arenas.ArenaState{
		ID:        uuid.New(),
		BossType:  "beowolf",
		BossLevel: arenas.BossLevel,
		MaxHealth: arenas.PoolBase,
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(arenas.Duration),
		Damage:    map[string]int{},
	}
}

func (ht *hubTest) arenaURL(instance, session string) string {
	return "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?mode=arena&instance=" + instance + "&session=" + session
}

func (ht *hubTest) dungeonPracticeURL(session string) string {
	return "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?mode=dungeon-practice&session=" + session
}

func (ht *hubTest) dungeonRunURL(session string) string {
	return "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?mode=dungeon&session=" + session
}

func (ht *hubTest) dialDungeonPractice(t *testing.T, session string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.dungeonPracticeURL(session), nil)
	if err != nil {
		t.Fatalf("dial dungeon practice: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func (ht *hubTest) dialDungeonRun(t *testing.T, session string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.dungeonRunURL(session), nil)
	if err != nil {
		t.Fatalf("dial dungeon run: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func (ht *hubTest) dialArena(t *testing.T, instance, session string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.arenaURL(instance, session), nil)
	if err != nil {
		t.Fatalf("dial arena %s: %v", instance, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// setArenaForGuild is the common arena fixture: one running arena for g1
// behind the given instances.
func (ht *hubTest) setArenaForGuild() *arenas.ArenaState {
	st := arenaState()
	ht.store.setArena("g1", st, nil)
	return st
}

type hubStateArena struct {
	ID       string `json:"id"`
	Boss     string `json:"boss"`
	BossName string `json:"bossName"`
	EndsAt   int64  `json:"endsAt"`
}

type hubStateDungeon struct {
	ID   string `json:"id"`
	Left int    `json:"left"`
}

type hubStateResponse struct {
	Arena        *hubStateArena   `json:"arena"`
	NextAt       *int64           `json:"nextAt"`
	Dungeon      *hubStateDungeon `json:"dungeon"`
	DungeonsLeft int              `json:"dungeonsLeft"`
}

func (ht *hubTest) getState(t *testing.T, instance, session string) (int, hubStateResponse) {
	t.Helper()
	url := ht.server.URL + "/apis/arena/state?instance=" + instance + "&session=" + session
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body hubStateResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	return resp.StatusCode, body
}

// room returns the arena's live room, failing when none runs.
func (ht *hubTest) room(t *testing.T, arenaID uuid.UUID) *room {
	t.Helper()
	ht.hub.mu.Lock()
	defer ht.hub.mu.Unlock()
	rm := ht.hub.rooms["arena:"+arenaID.String()]
	if rm == nil {
		t.Fatalf("no room runs for arena %s", arenaID)
	}
	return rm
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
// welcome of the current protocol.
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
	if w.V != protocol {
		t.Fatalf("welcome protocol version %d, want %d", w.V, protocol)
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

// readEnd reads messages until the fight's end screen arrives, skipping
// the snapshots in between.
type hubEnd struct {
	T      string `json:"t"`
	Won    bool   `json:"won"`
	Shares []struct {
		Name   string `json:"name"`
		Damage int    `json:"damage"`
		Liens  int64  `json:"liens"`
		Top    bool   `json:"top"`
	} `json:"shares"`
}

func readEnd(t *testing.T, conn *websocket.Conn) hubEnd {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var e hubEnd
		conn.SetReadDeadline(deadline)
		if err := conn.ReadJSON(&e); err != nil {
			t.Fatalf("read messages: %v", err)
		}
		if e.T == "end" {
			return e
		}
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
	store := NewDBStore(db, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), nil, false, nil, nil)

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

	// So is a suspended player's, until the suspension ends.
	for until, want := range map[time.Time]error{models.SuspendedForGood: ErrBadSession, time.Now().Add(-time.Minute): nil} {
		if err := db.UpdatePlayer(ctx, "77", ant.Set(&models.Players.SuspendedUntil, &until)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.SessionPlayer(ctx, session); !errors.Is(err, want) {
			t.Fatalf("suspended until %v: got %v, want %v", until, err, want)
		}
	}
}

// --- arena rooms and the state endpoint ------------------------------------

// TestStateNoArena: a guild with no running arena gets a null arena and the
// cooldown hint, never an error.
func TestStateNoArena(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	next := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	ht.store.setArena("g1", nil, &next)

	status, body := ht.getState(t, "i-1", "s1")
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	if body.Arena != nil {
		t.Errorf("arena = %+v, want null", body.Arena)
	}
	if body.Dungeon != nil {
		t.Errorf("dungeon = %+v, want null with no active run", body.Dungeon)
	}
	if body.NextAt == nil || *body.NextAt != next.Unix() {
		t.Errorf("nextAt = %v, want %d", body.NextAt, next.Unix())
	}
}

// TestStateActiveArena: the running arena's id, boss and deadline.
func TestStateActiveArena(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	st := ht.setArenaForGuild()

	status, body := ht.getState(t, "i-1", "s1")
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	if body.Arena == nil {
		t.Fatal("arena = null, want the running one")
	}
	if body.Arena.ID != st.ID.String() || body.Arena.Boss != "beowolf" {
		t.Errorf("arena = %+v, want id %s boss beowolf", body.Arena, st.ID)
	}
	if body.Arena.BossName != cards.Cards["beowolf"].Name {
		t.Errorf("bossName = %q, want %q", body.Arena.BossName, cards.Cards["beowolf"].Name)
	}
	if body.Arena.EndsAt != st.EndsAt.Unix() {
		t.Errorf("endsAt = %d, want %d", body.Arena.EndsAt, st.EndsAt.Unix())
	}
}

// TestStateDungeon: the state endpoint answers with the player's active
// run and their dungeons left, or a null dungeon when they have none.
func TestStateDungeon(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")

	// No active run: null dungeon, but the uses still show for the lobby.
	ht.store.setDungeonsLeft("a", 2)
	status, body := ht.getState(t, "i-1", "s1")
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	if body.Dungeon != nil {
		t.Errorf("dungeon = %+v, want null with no active run", body.Dungeon)
	}
	if body.DungeonsLeft != 2 {
		t.Errorf("dungeonsLeft = %d, want 2", body.DungeonsLeft)
	}

	// An active run: its id and the uses left.
	run := &models.Dungeon{ID: uuid.New(), PlayerID: "a", Seed: 1, GuildID: "g1", ChannelID: "c1"}
	ht.store.setActiveRun("a", run)
	status, body = ht.getState(t, "i-1", "s1")
	if status != http.StatusOK {
		t.Fatalf("status %d, want 200", status)
	}
	if body.Dungeon == nil {
		t.Fatal("dungeon = null, want the active run")
	}
	if body.Dungeon.ID != run.ID.String() || body.Dungeon.Left != 2 {
		t.Errorf("dungeon = %+v, want id %s and left 2", body.Dungeon, run.ID)
	}
}

// TestStateBadSession: an unknown session is refused.
func TestStateBadSession(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addInstance("i-1", "g1", "a")

	status, _ := ht.getState(t, "i-1", "not-a-session")
	if status != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", status)
	}
}

// TestStateForeignInstance: a session whose player is not in the instance
// is refused without leaking the arena.
func TestStateForeignInstance(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "someone-else")
	ht.setArenaForGuild()

	status, body := ht.getState(t, "i-1", "s1")
	if status != http.StatusForbidden {
		t.Fatalf("status %d, want 403", status)
	}
	if body.Arena != nil {
		t.Errorf("arena = %+v, want null", body.Arena)
	}
}

// TestArenaRefusesForeignInstance: a player the instance does not know is
// closed with 4006, and never enters the arena.
func TestArenaRefusesForeignInstance(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "someone-else")
	ht.setArenaForGuild()

	c := ht.dialArena(t, "i-1", "s1")
	ce := readClose(t, c)
	if ce.Code != 4006 || ce.Text != "foreign_instance" {
		t.Errorf("closed with %d (%s), want 4006 foreign_instance", ce.Code, ce.Text)
	}
	if calls := ht.store.enterCalls(); len(calls) != 0 {
		t.Errorf("Enter called for %v, want nothing", calls)
	}
}

// TestArenaNoArenaCloses4005: a guild without a running arena.
func TestArenaNoArenaCloses4005(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")

	c := ht.dialArena(t, "i-1", "s1")
	ce := readClose(t, c)
	if ce.Code != 4005 || ce.Text != "no_arena" {
		t.Errorf("closed with %d (%s), want 4005 no_arena", ce.Code, ce.Text)
	}
}

// TestArenaTwoInstancesShareRoom: two Activity instances of the same guild
// land in one fight, keyed by the arena.
func TestArenaTwoInstancesShareRoom(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addPlayer("s2", "b", "ruby")
	ht.store.addInstance("i-1", "g1", "a", "b")
	ht.store.addInstance("i-2", "g1", "a", "b")
	ht.setArenaForGuild()

	c1 := ht.dialArena(t, "i-1", "s1")
	w1 := readWelcome(t, c1)
	if len(w1.Roster) != 1 {
		t.Fatalf("first player's roster has %d entries, want 1", len(w1.Roster))
	}
	c2 := ht.dialArena(t, "i-2", "s2")
	w2 := readWelcome(t, c2)
	if len(w2.Roster) != 2 {
		t.Fatalf("second player's roster has %d entries, want 2", len(w2.Roster))
	}
	if n := roomCount(ht.hub); n != 1 {
		t.Fatalf("%d rooms run, want 1", n)
	}

	// Both see the same fight: a snapshot of each contains both players.
	for _, c := range []*websocket.Conn{c1, c2} {
		seen := false
		for i := 0; i < 20 && !seen; i++ {
			s := readSnapshot(t, c)
			seen = hasID(s, w1.ID) && hasID(s, w2.ID)
		}
		if !seen {
			t.Fatalf("no snapshot contained both players %d and %d", w1.ID, w2.ID)
		}
	}
}

// TestArenaFlushes: after a hit and one flush interval, the store saw the
// damage of both hitters and the pool growth of the second one.
func TestArenaFlushes(t *testing.T) {
	ht := newHubServer(t, HubOptions{FlushEvery: 50 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addPlayer("s2", "b", "ruby")
	ht.store.addInstance("i-1", "g1", "a", "b")
	st := ht.setArenaForGuild()

	c1 := ht.dialArena(t, "i-1", "s1")
	readWelcome(t, c1)
	c2 := ht.dialArena(t, "i-1", "s2")
	readWelcome(t, c2)

	rm := ht.room(t, st.ID)
	rm.mu.Lock()
	f := rm.mode.(*arenaMode).fight
	f.hitEnemy(f.players["a"], f.boss, 100)
	f.hitEnemy(f.players["b"], f.boss, 100)
	rm.mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for {
		found := false
		for _, f := range ht.store.flushCalls() {
			if f.arenaID == st.ID && f.damage["a"] > 0 && f.damage["b"] > 0 && f.grow == 1 {
				found = true
			}
		}
		if found {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no flush carried both players' damage and one growth: %+v", ht.store.flushCalls())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestArenaWinSendsEndThenCloses: the flush that wins sends the end screen
// with the shares, then the room closes with 4010 after EndScreen.
func TestArenaWinSendsEndThenCloses(t *testing.T) {
	ht := newHubServer(t, HubOptions{FlushEvery: 50 * time.Millisecond, EndScreen: 80 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	st := ht.setArenaForGuild()
	ht.store.setFlush(&arenas.FlushResult{
		Status:      models.ArenaWon,
		MaxHealth:   st.MaxHealth,
		DamageDealt: st.MaxHealth,
		Shares:      []arenas.Share{{PlayerID: "a", Damage: 5000, Liens: 600, Top: true}},
	}, nil)
	ht.store.setNames(map[string]string{"a": "Alice"})

	c := ht.dialArena(t, "i-1", "s1")
	readWelcome(t, c)

	end := readEnd(t, c)
	if !end.Won {
		t.Errorf("end message says lost, want won")
	}
	if len(end.Shares) != 1 {
		t.Fatalf("%d shares, want 1", len(end.Shares))
	}
	share := end.Shares[0]
	if share.Name != "Alice" || share.Damage != 5000 || share.Liens != 600 || !share.Top {
		t.Errorf("share = %+v, want Alice/5000/600/top", share)
	}

	ce := readClose(t, c)
	if ce.Code != 4010 || ce.Text != "arena_over" {
		t.Errorf("closed with %d (%s), want 4010 arena_over", ce.Code, ce.Text)
	}
}

// TestArenaLostWhenStoreSaysSo: a flush that reports the deadline's loss
// ends the fight with an empty share list.
func TestArenaLostWhenStoreSaysSo(t *testing.T) {
	ht := newHubServer(t, HubOptions{FlushEvery: 50 * time.Millisecond, EndScreen: 80 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	st := ht.setArenaForGuild()
	ht.store.setFlush(&arenas.FlushResult{
		Status:      models.ArenaLost,
		MaxHealth:   st.MaxHealth,
		DamageDealt: 1000,
	}, nil)

	c := ht.dialArena(t, "i-1", "s1")
	readWelcome(t, c)

	end := readEnd(t, c)
	if end.Won {
		t.Errorf("end message says won, want lost")
	}
	if len(end.Shares) != 0 {
		t.Errorf("%d shares, want none on a loss", len(end.Shares))
	}

	ce := readClose(t, c)
	if ce.Code != 4010 {
		t.Errorf("closed with %d (%s), want 4010", ce.Code, ce.Text)
	}
}

// TestArenaRoomRebuildsFromStore: a room built after a restart starts from
// the row's pool and every participant's saved damage.
func TestArenaRoomRebuildsFromStore(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	st := arenaState()
	st.Damage = map[string]int{"a": 300}
	st.DamageDealt = 300
	st.MaxHealth = arenas.PoolBase + arenas.PoolPerPlayer
	ht.store.setArena("g1", st, nil)

	c := ht.dialArena(t, "i-1", "s1")
	readWelcome(t, c)

	rm := ht.room(t, st.ID)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	f := rm.mode.(*arenaMode).fight
	if !f.hitOnce["a"] || len(f.hitOnce) != 1 {
		t.Errorf("hitters = %v, want only a", f.hitOnce)
	}
	if got := f.players["a"].dealt; got != 300 {
		t.Errorf("a's dealt = %v, want 300", got)
	}
	if f.boss.MaxHP != float64(st.MaxHealth) {
		t.Errorf("boss max hp = %v, want %d", f.boss.MaxHP, st.MaxHealth)
	}
	if hp := f.boss.HP; hp != float64(st.MaxHealth-300) {
		t.Errorf("boss hp = %v, want %d", hp, st.MaxHealth-300)
	}
}

// TestArenaClockEndsRoomWithoutRegularFlush: the arena's own clock running
// out ends the room from the tick (not the regular flush), shows the escape
// and closes with 4010, without the room locking itself up.
func TestArenaClockEndsRoomWithoutRegularFlush(t *testing.T) {
	ht := newHubServer(t, HubOptions{FlushEvery: time.Hour, EndScreen: 80 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")
	ht.store.addInstance("i-1", "g1", "a")
	st := arenaState()
	st.EndsAt = time.Now().Add(300 * time.Millisecond)
	ht.store.setArena("g1", st, nil)
	ht.store.setFlush(&arenas.FlushResult{Status: models.ArenaActive, MaxHealth: st.MaxHealth}, nil)

	c := ht.dialArena(t, "i-1", "s1")
	readWelcome(t, c)

	if end := readEnd(t, c); end.Won {
		t.Errorf("end message says won, want the boss's escape")
	}
	if ce := readClose(t, c); ce.Code != 4010 {
		t.Errorf("closed with %d (%s), want 4010", ce.Code, ce.Text)
	}
}

// --- dungeon practice rooms --------------------------------------------------

type dungeonWelcome struct {
	T    string  `json:"t"`
	V    int     `json:"v"`
	Mode string  `json:"mode"`
	ID   int     `json:"id"`
	Tile float64 `json:"tile"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	View struct {
		Room *dungeonRoomSnap     `json:"room"`
		Map  []dungeonMapRoomSnap `json:"map"`
	} `json:"view"`
}

type dungeonRoomSnap struct {
	I      int      `json:"i"`
	Rows   []string `json:"rows"`
	Locked bool     `json:"locked"`
}

type dungeonMapRoomSnap struct {
	X int    `json:"x"`
	Y int    `json:"y"`
	S string `json:"s"`
	R string `json:"r"`
}

type dungeonSnap struct {
	T    string          `json:"t"`
	View json.RawMessage `json:"view"`
	Ps   []struct {
		ID  int `json:"id"`
		Seq int `json:"sq"`
	} `json:"p"`
}

// readDungeonSnapshot reads messages until a dungeon snapshot arrives,
// skipping the roster broadcasts in between.
func readDungeonSnapshot(t *testing.T, conn *websocket.Conn) dungeonSnap {
	t.Helper()
	for {
		var s dungeonSnap
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err := conn.ReadJSON(&s); err != nil {
			t.Fatalf("read dungeon snapshot: %v", err)
		}
		if s.T == "s" {
			return s
		}
	}
}

// TestHubDungeonPractice: mode=dungeon-practice gives the player their own
// run over a fresh floor — a dungeon welcome, then snapshots carrying the
// room's tiles and the minimap's fog of war.
func TestHubDungeonPractice(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")

	c := ht.dialDungeonPractice(t, "s1")

	var w dungeonWelcome
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := c.ReadJSON(&w); err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	if w.T != "welcome" {
		t.Fatalf("first message is %q, want welcome", w.T)
	}
	if w.V != protocol {
		t.Errorf("welcome protocol version %d, want %d", w.V, protocol)
	}
	if w.Mode != "dungeon" {
		t.Errorf("welcome mode %q, want dungeon", w.Mode)
	}
	if w.Tile != 64 || w.W != 960 || w.H != 576 {
		t.Errorf("welcome world tile %v w %v h %v, want 64/960/576", w.Tile, w.W, w.H)
	}
	if w.ID == 0 {
		t.Error("welcome carries no wire id")
	}

	if w.View.Room == nil {
		t.Fatal("welcome carries no room")
	}
	if len(w.View.Room.Rows) != 9 {
		t.Fatalf("room has %d rows, want 9", len(w.View.Room.Rows))
	}
	for y, row := range w.View.Room.Rows {
		if len(row) != 15 {
			t.Fatalf("room row %d is %q (%d chars), want 15", y, row, len(row))
		}
	}
	if len(w.View.Map) == 0 {
		t.Fatal("welcome carries no minimap rooms")
	}
	// The start room is on the map, listed as the room the player is in.
	here := false
	for _, m := range w.View.Map {
		if m.S == "here" {
			here = true
		}
	}
	if !here {
		t.Errorf("minimap lists no room as here: %+v", w.View.Map)
	}
	s := readDungeonSnapshot(t, c)
	if s.View != nil {
		t.Errorf("a snapshot repeats the room nothing changed: %s", s.View)
	}
	if len(s.Ps) != 1 || s.Ps[0].ID != w.ID {
		t.Errorf("snapshot players %v, want only %d", s.Ps, w.ID)
	}

	// Inputs reach the run: the player moves, and the room keeps ticking.
	if err := c.WriteJSON(Input{T: "mv", X: 1, Seq: 1}); err != nil {
		t.Fatal(err)
	}
	var moved bool
	for i := 0; i < 40 && !moved; i++ {
		s2 := readDungeonSnapshot(t, c)
		moved = len(s2.Ps) == 1 && s2.Ps[0].Seq == 1
	}
	if !moved {
		t.Fatal("the run never applied the player's input")
	}
}

type dungeonEndMsg struct {
	T        string         `json:"t"`
	Mode     string         `json:"mode"`
	Won      bool           `json:"won"`
	Liens    int            `json:"liens"`
	Boxes    map[string]int `json:"boxes"`
	Dust     int            `json:"dust"`
	Practice bool           `json:"practice"`
}

// readDungeonEnd reads messages until the run's end screen arrives.
func readDungeonEnd(t *testing.T, conn *websocket.Conn) dungeonEndMsg {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var e dungeonEndMsg
		conn.SetReadDeadline(deadline)
		if err := conn.ReadJSON(&e); err != nil {
			t.Fatalf("read messages: %v", err)
		}
		if e.T == "end" {
			return e
		}
	}
}

// TestHubDungeonPracticeEnds: when the run ends the room sends the
// dungeon's end screen with the loot kept, holds it for the end screen,
// then closes with 4011 run_over.
func TestHubDungeonPracticeEnds(t *testing.T) {
	ht := newHubServer(t, HubOptions{EndScreen: 80 * time.Millisecond})
	ht.store.addPlayer("s1", "a", "ruby")

	c := ht.dialDungeonPractice(t, "s1")
	readWelcome(t, c)

	ht.hub.mu.Lock()
	rm := ht.hub.rooms["dungeon-practice:a"]
	ht.hub.mu.Unlock()
	if rm == nil {
		t.Fatal("no dungeon-practice room runs")
	}
	rm.mu.Lock()
	rm.mode.(*dungeonMode).run.phase = "won" // the boss room falls
	rm.mu.Unlock()

	end := readDungeonEnd(t, c)
	if !end.Won {
		t.Error("end message says lost, want won")
	}
	if end.Mode != "dungeon" || !end.Practice {
		t.Errorf("end message mode %q practice %v, want dungeon/true", end.Mode, end.Practice)
	}
	if end.Liens != 0 || len(end.Boxes) != 0 || end.Dust != 0 {
		t.Errorf("end message loot %d %v dust %d, want nothing banked yet", end.Liens, end.Boxes, end.Dust)
	}

	if ce := readClose(t, c); ce.Code != 4011 || ce.Text != "run_over" {
		t.Errorf("closed with %d (%s), want 4011 run_over", ce.Code, ce.Text)
	}
}

// --- real dungeon runs ---------------------------------------------------------

// startRun is the common real-run fixture: a player with an active run row
// and a payout the fake store answers every FinishRun with.
func startRun(t *testing.T, ht *hubTest) *models.Dungeon {
	t.Helper()
	ht.store.addPlayer("s1", "a", "ruby")
	run := &models.Dungeon{
		ID:         uuid.New(),
		PlayerID:   "a",
		Seed:       42,
		GuildID:    "g1",
		ChannelID:  "c1",
		LastSeenAt: time.Now(),
	}
	ht.store.setActiveRun("a", run)
	return run
}

// runRoom returns the run's live room, failing when none runs.
func runRoom(t *testing.T, ht *hubTest, runID uuid.UUID) *room {
	t.Helper()
	ht.hub.mu.Lock()
	defer ht.hub.mu.Unlock()
	rm := ht.hub.rooms["dungeon:"+runID.String()]
	if rm == nil {
		t.Fatalf("no room runs for dungeon run %s", runID)
	}
	return rm
}

// waitFor polls until check passes or the deadline passes.
func waitFor(check func() bool) bool {
	deadline := time.Now().Add(2 * time.Second)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestHubDungeonRunSavesAndFinishes: mode=dungeon rebuilds the player's run
// from its row, saves the progress when it changes, and — when the run ends
// — finishes it once, shows the payout, then closes with 4011.
func TestHubDungeonRunSavesAndFinishes(t *testing.T) {
	ht := newHubServer(t, HubOptions{EndScreen: 80 * time.Millisecond})
	run := startRun(t, ht)
	ht.store.setFinishReward(&dungeons.Reward{
		Liens: 123,
		Boxes: map[models.LootBoxType]int{models.LootBoxClassic: 1},
		Dust:  2,
		Won:   true,
	})

	c := ht.dialDungeonRun(t, "s1")
	readWelcome(t, c)

	// The connect refreshed the row.
	if !waitFor(func() bool {
		for _, sc := range ht.store.saveCalls() {
			if sc.runID == run.ID {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("no SaveRun for the run %s after the connect: %+v", run.ID, ht.store.saveCalls())
	}

	// Progress worth saving reaches the store through the tick.
	rm := runRoom(t, ht, run.ID)
	live := rm.mode.(*dungeonMode).run
	rm.mu.Lock()
	live.changed = true
	rm.mu.Unlock()
	if !waitFor(func() bool {
		n := 0
		for _, sc := range ht.store.saveCalls() {
			if sc.runID == run.ID {
				n++
			}
		}
		return n >= 2
	}) {
		t.Fatalf("no second SaveRun after progress: %+v", ht.store.saveCalls())
	}

	// The boss room falls: the store finishes the run exactly once, after
	// saving the tick that cleared it.
	rm.mu.Lock()
	live.phase = "won"
	live.cleared[live.cur] = true
	live.changed = true
	finalRoom := live.cur
	rm.mu.Unlock()

	end := readDungeonEnd(t, c)
	if !end.Won {
		t.Error("end message says lost, want won")
	}
	if end.Practice {
		t.Error("end message says practice, want a real run")
	}
	if end.Liens != 123 {
		t.Errorf("end message liens = %d, want 123: the payout's", end.Liens)
	}
	if end.Dust != 2 {
		t.Errorf("end message dust = %d, want 2: the payout's", end.Dust)
	}
	if end.Boxes["classic"] != 1 || len(end.Boxes) != 1 {
		t.Errorf("end message boxes = %v, want {classic: 1}", end.Boxes)
	}

	calls := ht.store.finishCallsMade()
	if len(calls) != 1 || calls[0].runID != run.ID || !calls[0].won {
		t.Fatalf("FinishRun calls = %+v, want one for run %s won", calls, run.ID)
	}
	if ls := calls[0].lastSave; ls == nil || !slices.Contains(ls.Cleared, finalRoom) {
		t.Errorf("the last save before the finish lacks the final room %d: %+v", finalRoom, ls)
	}

	if ce := readClose(t, c); ce.Code != 4011 || ce.Text != "run_over" {
		t.Errorf("closed with %d (%s), want 4011 run_over", ce.Code, ce.Text)
	}
}

// TestHubDungeonNoRun: a player without an active run is closed with 4012
// before anything else happens.
func TestHubDungeonNoRun(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	ht.store.addPlayer("s1", "a", "ruby")

	c := ht.dialDungeonRun(t, "s1")
	ce := readClose(t, c)
	if ce.Code != 4012 || ce.Text != "no_run" {
		t.Errorf("closed with %d (%s), want 4012 no_run", ce.Code, ce.Text)
	}
	if calls := ht.store.saveCalls(); len(calls) != 0 {
		t.Errorf("SaveRun calls = %+v, want none", calls)
	}
}
