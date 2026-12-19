package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"uuid"
)

// fakeDuels is an in-memory DuelSource: one duel, a version counter, a
// per-viewer state that names the viewer and version, and a log of picks.
type fakeDuels struct {
	mu       sync.Mutex
	id       uuid.UUID
	missing  bool
	gone     bool // the duel vanished after the room started
	version  int
	sides    map[string]int
	turn     []byte
	end      []byte
	pickErr  error
	picks    []string
	channel  []ChannelDuel
	watching []int

	failFor  map[string]int      // viewer -> Messages calls still to fail
	afterMsg func(viewer string) // called (unlocked) after each rendered Messages
}

func newFakeDuels() *fakeDuels {
	return &fakeDuels{id: uuid.New(), sides: map[string]int{"a": 0, "b": 1}}
}

func (f *fakeDuels) Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.missing {
		return uuid.Nil(), ErrNoDuel
	}
	if duelID != "" && duelID != f.id.String() {
		return uuid.Nil(), ErrNoDuel
	}
	if _, ok := f.sides[playerID]; !ok && duelID == "" {
		return uuid.Nil(), ErrNoDuel
	}
	return f.id, nil
}

func (f *fakeDuels) Version(ctx context.Context, id uuid.UUID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone {
		return "", ErrNoDuel
	}
	return fmt.Sprint(f.version), nil
}

func (f *fakeDuels) Side(ctx context.Context, id uuid.UUID, playerID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.sides[playerID]; ok {
		return s, nil
	}
	return -1, nil
}

func (f *fakeDuels) Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error) {
	f.mu.Lock()
	if f.failFor[viewer] > 0 {
		f.failFor[viewer]--
		f.mu.Unlock()
		return nil, nil, nil, errors.New("render failed")
	}
	f.watching = append(f.watching, watching)
	state = []byte(fmt.Sprintf(`{"t":"state","for":%q,"v":%d,"watching":%d}`, viewer, f.version, watching))
	turn, end, hook := f.turn, f.end, f.afterMsg
	f.mu.Unlock()
	if hook != nil {
		hook(viewer)
	}
	return state, turn, end, nil
}

func (f *fakeDuels) Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pickErr != nil {
		return f.pickErr
	}
	f.picks = append(f.picks, id.String()+"/"+playerID+"/"+choice)
	return nil
}

func (f *fakeDuels) ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if channelID != "c1" {
		return nil, nil
	}
	return f.channel, nil
}

// set mutates the fake under its lock.
func (f *fakeDuels) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// advance plays a turn from outside the room, as the engine's timeout does.
func (f *fakeDuels) advance(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	f.turn = []byte(fmt.Sprintf(`{"t":"turn","n":%d}`, n))
}

func (f *fakeDuels) finish() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	f.end = []byte(`{"t":"end","winner":0}`)
}

func (f *fakeDuels) pickLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.picks...)
}

// fakeGrimm is an in-memory GrimmSource: one solo fight owned by player a.
// Its pick errors are user-facing like the real adapter's, its state names
// the viewer and version, and picks and flees are logged.
type fakeGrimm struct {
	mu       sync.Mutex
	id       uuid.UUID
	missing  bool // Find answers ErrNoDuel: the player has no fight
	finished bool // the fight ended: the end screen is set
	version  int
	turn     []byte
	end      []byte
	picks    []string
	flees    []string
	rewards  map[string]int
}

func newFakeGrimm() *fakeGrimm {
	return &fakeGrimm{id: uuid.New(), rewards: map[string]int{}}
}

func (f *fakeGrimm) Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// The duelID means nothing here: a grimm fight is the caller's own.
	if f.missing || playerID != "a" {
		return uuid.Nil(), ErrNoDuel
	}
	return f.id, nil
}

func (f *fakeGrimm) Version(ctx context.Context, id uuid.UUID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fmt.Sprint(f.version), nil
}

func (f *fakeGrimm) Side(ctx context.Context, id uuid.UUID, playerID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if playerID == "a" {
		return 0, nil
	}
	return -1, nil
}

func (f *fakeGrimm) Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	side := -1
	if viewer == "a" {
		side = 0
	}
	status := "active"
	if f.finished {
		status = "finished"
	}
	state = []byte(fmt.Sprintf(`{"t":"state","for":%q,"v":%d,"side":%d,"watching":%d,"status":%q}`, viewer, f.version, side, watching, status))
	return state, f.turn, f.end, nil
}

func (f *fakeGrimm) Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finished {
		// The real adapter maps the engine's refusal through pve.Friendly;
		// the db test pins that mapping.
		return errors.New("This fight is over.")
	}
	f.picks = append(f.picks, id.String()+"/"+playerID+"/"+choice)
	f.version++
	f.turn = []byte(fmt.Sprintf(`{"t":"turn","n":%d}`, f.version))
	return nil
}

func (f *fakeGrimm) Flee(ctx context.Context, id uuid.UUID, playerID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flees = append(f.flees, playerID)
	if f.finished {
		return nil // already over: the real adapter no-ops here too
	}
	f.finished = true
	f.version++
	f.end = grimmEndJSON(-1, "fled", nil)
	return nil
}

func (f *fakeGrimm) ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error) {
	return nil, nil
}

func (f *fakeGrimm) RewardsLeft(ctx context.Context, playerID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if left, ok := f.rewards[playerID]; ok {
		return left, nil
	}
	return 10, nil
}

// set mutates the fake under its lock.
func (f *fakeGrimm) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// finish ends the fight from outside the room, as a timeout would.
func (f *fakeGrimm) finish(notes ...string) {
	f.set(func() {
		f.finished = true
		f.version++
		f.end = grimmEndJSON(0, "win", notes)
	})
}

func (f *fakeGrimm) setRewards(rewards map[string]int) {
	f.set(func() { f.rewards = rewards })
}

func (f *fakeGrimm) pickLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.picks...)
}

func (f *fakeGrimm) fleeLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.flees...)
}

// grimmEndJSON builds an end screen like the duels view builders do.
func grimmEndJSON(winner int, reason string, notes []string) []byte {
	b, _ := json.Marshal(map[string]any{"t": "end", "winner": winner, "reason": reason, "notes": notes})
	return b
}

// TestDuelRoomIgnoresFlee: a duel room has no flee, the message changes
// nothing and the socket keeps working.
func TestDuelRoomIgnoresFlee(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	if err := conn.WriteJSON(map[string]string{"t": "flee"}); err != nil {
		t.Fatal(err)
	}
	// Nothing answers a flee and the version does not move: silence.
	conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var m duelMsg
	if err := conn.ReadJSON(&m); err == nil {
		t.Errorf("flee got %+v, want silence", m)
	}

	// The room is still alive and the fighter can still pick.
	if err := conn.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	want := fd.id.String() + "/a/dash"
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := fd.pickLog(); len(got) == 1 && got[0] == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("picks = %v, want [%s]", fd.pickLog(), want)
}

func (ht *hubTest) duelURL(session, duel string) string {
	u := "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?mode=duel&session=" + session
	if duel != "" {
		u += "&duel=" + duel
	}
	return u
}

func (ht *hubTest) dialDuel(t *testing.T, session, duel string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.duelURL(session, duel), nil)
	if err != nil {
		t.Fatalf("dial duel: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// duelHub is a hub over a fake duel source with players a and b fighting
// and c watching.
func duelHub(t *testing.T, opts HubOptions) (*hubTest, *fakeDuels) {
	t.Helper()
	fd := newFakeDuels()
	opts.Duels = fd
	ht := newHubServer(t, opts)
	ht.store.addPlayer("sa", "a", "ruby")
	ht.store.addPlayer("sb", "b", "ruby")
	ht.store.addPlayer("sc", "c", "ruby")
	return ht, fd
}

type duelMsg struct {
	T        string `json:"t"`
	For      string `json:"for"`
	V        int    `json:"v"`
	Mode     string `json:"mode"`
	ID       string `json:"id"`
	Side     *int   `json:"side"`
	N        int    `json:"n"`
	M        string `json:"m"`
	Watching int    `json:"watching"`
}

func readDuel(t *testing.T, conn *websocket.Conn, within time.Duration) duelMsg {
	t.Helper()
	var m duelMsg
	conn.SetReadDeadline(time.Now().Add(within))
	if err := conn.ReadJSON(&m); err != nil {
		t.Fatalf("read duel message: %v", err)
	}
	return m
}

func wantDuel(t *testing.T, conn *websocket.Conn, kind string) duelMsg {
	t.Helper()
	m := readDuel(t, conn, 5*time.Second)
	if m.T != kind {
		t.Fatalf("got %q message, want %q", m.T, kind)
	}
	return m
}

func TestDuelRoomNoDuel(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	fd.set(func() { fd.missing = true })
	conn := ht.dialDuel(t, "sa", "")
	if ce := readClose(t, conn); ce.Code != closeNoDuel {
		t.Errorf("close code %d, want %d", ce.Code, closeNoDuel)
	}

	// A hub without a duel source refuses the mode the same way.
	plain := newHubServer(t, HubOptions{})
	plain.store.addPlayer("sa", "a", "ruby")
	conn = plain.dialDuel(t, "sa", "")
	if ce := readClose(t, conn); ce.Code != closeNoDuel {
		t.Errorf("close code %d without a source, want %d", ce.Code, closeNoDuel)
	}
}

func TestDuelRoomWelcomeThenState(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})

	conn := ht.dialDuel(t, "sa", "")
	w := wantDuel(t, conn, "welcome")
	if w.V != 1 || w.Mode != "duel" || w.ID != "a" || w.Side == nil || *w.Side != 0 {
		t.Errorf("fighter welcome = %+v, want v1 duel a side 0", w)
	}
	if s := wantDuel(t, conn, "state"); s.For != "a" {
		t.Errorf("state for %q, want a", s.For)
	}

	spec := ht.dialDuel(t, "sc", fd.id.String())
	w = wantDuel(t, spec, "welcome")
	if w.Side == nil || *w.Side != -1 {
		t.Errorf("spectator welcome = %+v, want side -1", w)
	}
	if s := wantDuel(t, spec, "state"); s.For != "c" || s.Watching != 1 {
		t.Errorf("spectator state = %+v, want for c watching 1", s)
	}
}

func TestDuelRoomRelaysPick(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	if err := conn.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	want := fd.id.String() + "/a/dash"
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := fd.pickLog(); len(got) == 1 && got[0] == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("picks = %v, want [%s]", fd.pickLog(), want)
}

func TestDuelRoomRefusesSecondPick(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	fd.set(func() { fd.pickErr = errors.New("you already locked in") })
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	if err := conn.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	m := wantDuel(t, conn, "err")
	if m.M != "you already locked in" {
		t.Errorf("err message %q, want the engine's text", m.M)
	}
}

func TestDuelRoomSpectatorPickIgnored(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	spec := ht.dialDuel(t, "sc", fd.id.String())
	wantDuel(t, spec, "welcome")
	wantDuel(t, spec, "state")

	fd.set(func() { fd.pickErr = errors.New("must not be asked") })
	if err := spec.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	// The room answers nothing: no err, no pick.
	spec.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var m duelMsg
	if err := spec.ReadJSON(&m); err == nil {
		t.Errorf("spectator got %+v, want silence", m)
	}
	fd.set(func() { fd.pickErr = nil })
	if got := fd.pickLog(); len(got) != 0 {
		t.Errorf("picks = %v, want none", got)
	}
}

func TestDuelRoomPicksUpExternalTurn(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	a := ht.dialDuel(t, "sa", "")
	spec := ht.dialDuel(t, "sc", fd.id.String())
	for _, conn := range []*websocket.Conn{a, spec} {
		wantDuel(t, conn, "welcome")
		wantDuel(t, conn, "state")
	}
	// The spectator's arrival may have refreshed the fighter's state.
	fd.advance(1)

	for name, conn := range map[string]*websocket.Conn{"fighter": a, "spectator": spec} {
		var turn *duelMsg
		for {
			m := readDuel(t, conn, 1500*time.Millisecond)
			if m.T == "turn" {
				turn = &m
				break
			}
		}
		if turn.N != 1 {
			t.Errorf("%s turn n = %d, want 1", name, turn.N)
		}
		var s duelMsg
		for s.V != 1 {
			s = wantDuel(t, conn, "state")
		}
	}
}

func TestDuelRoomNeverSendsOpponentPick(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: 50 * time.Millisecond})
	a := ht.dialDuel(t, "sa", "")
	b := ht.dialDuel(t, "sb", "")
	fd.advance(1)

	for who, conn := range map[string]*websocket.Conn{"a": a, "b": b} {
		for {
			m := readDuel(t, conn, 3*time.Second)
			if m.T == "state" && m.For != who {
				t.Fatalf("player %s received the state rendered for %s", who, m.For)
			}
			if m.T == "state" && m.V == 1 {
				break
			}
		}
	}
}

func TestDuelRoomFinishedDuelSendsEnd(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{EndScreen: 200 * time.Millisecond})
	fd.finish()

	conn := ht.dialDuel(t, "sc", fd.id.String())
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")
	wantDuel(t, conn, "end")
	start := time.Now()
	if ce := readClose(t, conn); ce.Code != closeDuelOver {
		t.Errorf("close code %d, want %d", ce.Code, closeDuelOver)
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Errorf("closed after %v, want the end screen held first", time.Since(start))
	}
}

func TestDuelRoomEndBroadcastOnce(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: 50 * time.Millisecond, EndScreen: 300 * time.Millisecond})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")
	fd.finish()

	ends := 0
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		var m duelMsg
		if err := conn.ReadJSON(&m); err != nil {
			var ce *websocket.CloseError
			if !errors.As(err, &ce) || ce.Code != closeDuelOver {
				t.Fatalf("read: %v, want close %d", err, closeDuelOver)
			}
			break
		}
		if m.T == "end" {
			ends++
		}
	}
	if ends != 1 {
		t.Errorf("end sent %d times, want once", ends)
	}
}

func TestDuelRoomReplacesSameFighter(t *testing.T) {
	ht, _ := duelHub(t, HubOptions{})
	first := ht.dialDuel(t, "sa", "")
	wantDuel(t, first, "welcome")
	second := ht.dialDuel(t, "sa", "")
	wantDuel(t, second, "welcome")

	if ce := readClose(t, first); ce.Code != closeReplaced {
		t.Errorf("first socket closed with %d, want %d", ce.Code, closeReplaced)
	}
	wantDuel(t, second, "state")
}

func TestDuelRoomStopsWhenIdle(t *testing.T) {
	ht, _ := duelHub(t, HubOptions{IdleStop: 50 * time.Millisecond})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	conn.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ht.hub.mu.Lock()
		n := len(ht.hub.duelRooms)
		ht.hub.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the empty duel room never stopped")
}

func TestStateIncludesDuel(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{})
	ht.store.addInstance("i-1", "g1", "a", "c")
	fd.set(func() { fd.channel = []ChannelDuel{{ID: fd.id.String(), Names: [2]string{"Ruby", "Weiss"}, Turn: 2}} })

	get := func(session, query string) map[string]json.RawMessage {
		t.Helper()
		resp, err := http.Get(ht.server.URL + "/apis/arena/state?instance=i-1&session=" + session + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body map[string]json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	body := get("sa", "&channel=c1")
	var duel struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body["duel"], &duel); err != nil || duel.ID != fd.id.String() {
		t.Errorf("duel = %s, want id %s", body["duel"], fd.id)
	}
	var list []ChannelDuel
	if err := json.Unmarshal(body["channelDuels"], &list); err != nil || len(list) != 1 || list[0].Turn != 2 || list[0].Names[1] != "Weiss" {
		t.Errorf("channelDuels = %s, want the fake's duel", body["channelDuels"])
	}

	// A player with no duel gets null; no channel param gives an empty list.
	body = get("sc", "")
	if string(body["duel"]) != "null" {
		t.Errorf("duel = %s, want null", body["duel"])
	}
	if string(body["channelDuels"]) != "[]" {
		t.Errorf("channelDuels = %s, want []", body["channelDuels"])
	}
}

// duelRoomOf is the running room of the fake's duel.
func duelRoomOf(t *testing.T, ht *hubTest, fd *fakeDuels) *duelRoom {
	t.Helper()
	ht.hub.mu.Lock()
	defer ht.hub.mu.Unlock()
	rm := ht.hub.duelRooms["duel:"+fd.id.String()]
	if rm == nil {
		t.Fatal("no duel room")
	}
	return rm
}

// TestDuelRoomTurnSurvivesAJoin: a turn resolves, a client joins before the
// next poll; the client already connected still receives the turn. The
// ticker is out of the way and the poll is run by hand.
func TestDuelRoomTurnSurvivesAJoin(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: time.Hour})
	a := ht.dialDuel(t, "sa", "")
	wantDuel(t, a, "welcome")
	wantDuel(t, a, "state")

	fd.advance(1)
	b := ht.dialDuel(t, "sb", "")
	wantDuel(t, b, "welcome")
	if s := wantDuel(t, b, "state"); s.V != 1 {
		t.Fatalf("joiner state v = %d, want 1", s.V)
	}

	// The joiner was rendered at version 1, so only a is behind.
	duelRoomOf(t, ht, fd).poll()
	for {
		m := readDuel(t, a, 2*time.Second)
		if m.T == "turn" {
			if m.N != 1 {
				t.Errorf("turn n = %d, want 1", m.N)
			}
			return
		}
	}
}

// TestDuelRoomRetriesAFailedRender: a render that fails for one viewer is
// not marked delivered; the next poll gives that viewer the new state and
// the turn.
func TestDuelRoomRetriesAFailedRender(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: time.Hour})
	a := ht.dialDuel(t, "sa", "")
	wantDuel(t, a, "welcome")
	wantDuel(t, a, "state")
	b := ht.dialDuel(t, "sb", "")
	wantDuel(t, b, "welcome")
	wantDuel(t, b, "state")

	fd.set(func() { fd.failFor = map[string]int{"b": 1} })
	fd.advance(1)
	rm := duelRoomOf(t, ht, fd)
	rm.poll()
	wantDuel(t, a, "turn")
	if s := wantDuel(t, a, "state"); s.V != 1 {
		t.Fatalf("a state v = %d, want 1", s.V)
	}

	// b got nothing: its render failed and the version did not advance for it.
	rm.poll()
	if m := wantDuel(t, b, "turn"); m.N != 1 {
		t.Errorf("b turn n = %d, want 1", m.N)
	}
	if s := wantDuel(t, b, "state"); s.V != 1 {
		t.Errorf("b state v = %d, want 1", s.V)
	}
}

// TestDuelRoomCatchesUpAJoinerOvertakenByAPoll: the duel moves between the
// joiner's render and its registration; the joiner still ends up on the
// new state and gets the end screen.
func TestDuelRoomCatchesUpAJoinerOvertakenByAPoll(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: time.Hour})
	a := ht.dialDuel(t, "sa", "")
	wantDuel(t, a, "welcome")
	wantDuel(t, a, "state")

	// The duel finishes and a poll runs right after b's greeting was
	// rendered, before b is registered, so the poll does not see b.
	rm := duelRoomOf(t, ht, fd)
	var fired atomic.Bool
	fd.set(func() {
		fd.afterMsg = func(viewer string) {
			if viewer == "b" && fired.CompareAndSwap(false, true) {
				fd.finish()
				rm.poll()
			}
		}
	})
	b := ht.dialDuel(t, "sb", "")
	wantDuel(t, b, "welcome")
	if s := wantDuel(t, b, "state"); s.V != 0 {
		t.Fatalf("joiner greeted at v = %d, want 0", s.V)
	}

	rm.poll()
	if s := wantDuel(t, b, "state"); s.V != 1 {
		t.Errorf("caught-up state v = %d, want 1", s.V)
	}
	wantDuel(t, b, "end")
}

// TestDuelRoomVanishedDuelCloses: the duel disappears under a running room.
func TestDuelRoomVanishedDuelCloses(t *testing.T) {
	ht, fd := duelHub(t, HubOptions{DuelPoll: 50 * time.Millisecond})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	fd.set(func() { fd.gone = true })
	if ce := readClose(t, conn); ce.Code != closeNoDuel {
		t.Errorf("close code %d, want %d", ce.Code, closeNoDuel)
	}
}

// TestDuelRoomHubStopClosesClients: Hub.Stop ends an open duel room.
func TestDuelRoomHubStopClosesClients(t *testing.T) {
	ht, _ := duelHub(t, HubOptions{})
	conn := ht.dialDuel(t, "sa", "")
	wantDuel(t, conn, "welcome")
	done := make(chan struct{})
	go func() { ht.hub.Stop(); close(done) }()
	if ce := readClose(t, conn); ce.Code != websocket.CloseGoingAway {
		t.Errorf("close code %d, want %d", ce.Code, websocket.CloseGoingAway)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not return")
	}
}
