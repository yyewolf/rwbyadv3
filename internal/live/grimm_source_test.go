package live

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// The fake grimm source satisfies the source interface the room consumes.
var _ GrimmSource = (*fakeGrimm)(nil)

// grimmEndMsg is the end screen of a Grimm fight.
type grimmEndMsg struct {
	T      string   `json:"t"`
	Winner int      `json:"winner"`
	Reason string   `json:"reason"`
	Notes  []string `json:"notes"`
	// Raw, so a missing object reads as empty.
	Rewards json.RawMessage `json:"rewards"`
}

// readGrimmEnd reads messages until the fight's end screen arrives, skipping
// the states in between.
func readGrimmEnd(t *testing.T, conn *websocket.Conn) grimmEndMsg {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var e grimmEndMsg
		conn.SetReadDeadline(deadline)
		if err := conn.ReadJSON(&e); err != nil {
			t.Fatalf("read messages: %v", err)
		}
		if e.T == "end" {
			return e
		}
	}
}

func (ht *hubTest) grimmURL(session string) string {
	return "ws" + strings.TrimPrefix(ht.server.URL, "http") + "/apis/arena/ws?mode=grimm&session=" + session
}

func (ht *hubTest) dialGrimm(t *testing.T, session string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(ht.grimmURL(session), nil)
	if err != nil {
		t.Fatalf("dial grimm: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// grimmHub is a hub over a fake grimm source with player a fighting and
// player c without a fight.
func grimmHub(t *testing.T, opts HubOptions) (*hubTest, *fakeGrimm) {
	t.Helper()
	fg := newFakeGrimm()
	opts.Grimm = fg
	ht := newHubServer(t, opts)
	ht.store.addPlayer("sa", "a", "ruby")
	ht.store.addPlayer("sc", "c", "ruby")
	return ht, fg
}

// grimmRoomOf is the running room of the fake's fight.
func grimmRoomOf(t *testing.T, ht *hubTest, fg *fakeGrimm) *duelRoom {
	t.Helper()
	ht.hub.mu.Lock()
	defer ht.hub.mu.Unlock()
	rm := ht.hub.duelRooms["grimm:"+fg.id.String()]
	if rm == nil {
		t.Fatal("no grimm room")
	}
	return rm
}

// TestGrimmJoinAsFighter: mode=grimm greets the fight's player as side 0
// and sends their state, with nobody watching.
func TestGrimmJoinAsFighter(t *testing.T) {
	ht, _ := grimmHub(t, HubOptions{})

	conn := ht.dialGrimm(t, "sa")
	w := wantDuel(t, conn, "welcome")
	if w.V != 1 || w.ID != "a" || w.Side == nil || *w.Side != 0 {
		t.Errorf("fighter welcome = %+v, want v1 a side 0", w)
	}
	s := wantDuel(t, conn, "state")
	if s.For != "a" {
		t.Errorf("state for %q, want a", s.For)
	}
	if s.Watching != 0 {
		t.Errorf("state watching = %d, want 0: nobody watches a grimm fight", s.Watching)
	}
}

// TestGrimmNoFightCloses4013: a player without an active solo fight, or a
// hub without a grimm source at all, is closed with 4013.
func TestGrimmNoFightCloses4013(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{})
	fg.set(func() { fg.missing = true })
	conn := ht.dialGrimm(t, "sa")
	if ce := readClose(t, conn); ce.Code != closeNoDuel {
		t.Errorf("close code %d, want %d", ce.Code, closeNoDuel)
	}

	// A hub without a grimm source refuses the mode the same way.
	plain := newHubServer(t, HubOptions{})
	plain.store.addPlayer("sa", "a", "ruby")
	conn = plain.dialGrimm(t, "sa")
	if ce := readClose(t, conn); ce.Code != closeNoDuel {
		t.Errorf("close code %d without a source, want %d", ce.Code, closeNoDuel)
	}
}

// TestGrimmPickRelaysAndPolls: the player's pick reaches the source and the
// poll that follows delivers the resolved turn and the new state.
func TestGrimmPickRelaysAndPolls(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{})
	conn := ht.dialGrimm(t, "sa")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	if err := conn.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	want := fg.id.String() + "/a/dash"
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := fg.pickLog(); len(got) == 1 && got[0] == want {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := fg.pickLog(); len(got) != 1 || got[0] != want {
		t.Fatalf("picks = %v, want [%s]", got, want)
	}

	if m := wantDuel(t, conn, "turn"); m.N != 1 {
		t.Errorf("turn n = %d, want 1", m.N)
	}
	if s := wantDuel(t, conn, "state"); s.V != 1 {
		t.Errorf("state v = %d, want 1", s.V)
	}
}

// TestGrimmFleeEndsRoomOnce: two flee messages end the fight once, deliver
// one end screen and close the room with 4014 after it.
func TestGrimmFleeEndsRoomOnce(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{DuelPoll: time.Hour, EndScreen: 300 * time.Millisecond})
	conn := ht.dialGrimm(t, "sa")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	// Two flees in a row: the first ends the fight and delivers the end
	// screen through the poll that follows it, the second is a no-op.
	for i := 0; i < 2; i++ {
		if err := conn.WriteJSON(map[string]string{"t": "flee"}); err != nil {
			t.Fatal(err)
		}
	}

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
	if got := fg.fleeLog(); len(got) != 2 {
		t.Errorf("flees = %v, want two", got)
	}
}

// TestGrimmPickAfterFinishGetsFriendlyError: a pick that races the fight's
// end answers the friendly refusal, and the end screen was sent regardless.
func TestGrimmPickAfterFinishGetsFriendlyError(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{DuelPoll: 50 * time.Millisecond, EndScreen: 500 * time.Millisecond})
	conn := ht.dialGrimm(t, "sa")
	wantDuel(t, conn, "welcome")
	wantDuel(t, conn, "state")

	fg.finish("Your card +5 XP and 80 Ⱡ.")

	end := readGrimmEnd(t, conn)
	if end.Reason != "win" {
		t.Errorf("end reason = %q, want win", end.Reason)
	}

	if err := conn.WriteJSON(map[string]string{"t": "pick", "c": "dash"}); err != nil {
		t.Fatal(err)
	}
	m := wantDuel(t, conn, "err")
	if m.M != "This fight is over." {
		t.Errorf("err message %q, want the friendly refusal", m.M)
	}

	if ce := readClose(t, conn); ce.Code != closeDuelOver {
		t.Errorf("close code %d, want %d", ce.Code, closeDuelOver)
	}
}

// TestGrimmReconnectAfterEnd: a reconnect while the end screen is still up
// lands in the same fight and gets the state and the end screen again, the
// reward notes included.
func TestGrimmReconnectAfterEnd(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{DuelPoll: time.Hour, EndScreen: 200 * time.Millisecond})
	a := ht.dialGrimm(t, "sa")
	wantDuel(t, a, "welcome")
	wantDuel(t, a, "state")

	// The fight ends outside the room's help; the hand poll delivers the
	// end screen to the connected client.
	fg.finish("Your card +5 XP and 80 Ⱡ.")
	grimmRoomOf(t, ht, fg).poll()
	if end := readGrimmEnd(t, a); len(end.Notes) == 0 {
		t.Fatal("the first end screen carries no notes")
	}
	a.Close()

	b := ht.dialGrimm(t, "sa")
	wantDuel(t, b, "welcome")
	wantDuel(t, b, "state")
	end := readGrimmEnd(t, b)
	if len(end.Notes) != 1 || end.Notes[0] != "Your card +5 XP and 80 Ⱡ." {
		t.Errorf("reconnect end notes = %v, want the pick's reward lines", end.Notes)
	}
}

// grimmStateBody is the part of the state endpoint's answer the grimm fields
// live in.
type grimmStateBody struct {
	Grimm *struct {
		ID string `json:"id"`
	} `json:"grimm"`
	GrimmRewardsLeft int `json:"grimmRewardsLeft"`
}

func grimmStateGet(t *testing.T, ht *hubTest, session string) grimmStateBody {
	t.Helper()
	resp, err := http.Get(ht.server.URL + "/apis/arena/state?instance=i-1&session=" + session)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body grimmStateBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

// TestStateIncludesGrimm: the state endpoint names the player's active solo
// fight and their rewards left, and answers null for a fightless player.
func TestStateIncludesGrimm(t *testing.T) {
	ht, fg := grimmHub(t, HubOptions{})
	ht.store.addInstance("i-1", "g1", "a", "c")
	fg.setRewards(map[string]int{"a": 7})

	body := grimmStateGet(t, ht, "sa")
	if body.Grimm == nil || body.Grimm.ID != fg.id.String() {
		t.Errorf("grimm = %+v, want id %s", body.Grimm, fg.id)
	}
	if body.GrimmRewardsLeft != 7 {
		t.Errorf("grimmRewardsLeft = %d, want 7", body.GrimmRewardsLeft)
	}

	// A player without a fight gets null and the untouched cap.
	body = grimmStateGet(t, ht, "sc")
	if body.Grimm != nil {
		t.Errorf("grimm = %+v, want null", body.Grimm)
	}
	if body.GrimmRewardsLeft != 10 {
		t.Errorf("grimmRewardsLeft = %d, want 10", body.GrimmRewardsLeft)
	}
}
