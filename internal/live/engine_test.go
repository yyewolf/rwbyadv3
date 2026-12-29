package live

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// An input lands where the client played it, not at the next step: half a step
// one way and half the other leaves the player where they were.
func TestInputsLandBetweenSteps(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	p := f.players["a"]
	p.Pos = vec{100, 320}
	f.Input("a", Input{T: "mv", X: 1})
	f.Input("a", Input{T: "mv", X: -1, Seq: 2, At: tick / 2})
	f.Step(tick)
	if math.Abs(p.Pos.X-100) > 1e-9 {
		t.Errorf("x = %v after half a step each way, want 100", p.Pos.X)
	}
	if got := p.snap(); got.Seq != 2 || got.Age != tick/2 {
		t.Errorf("snapshot acks input %d aged %v, want 2 aged %v", got.Seq, got.Age, tick/2)
	}
	// However many inputs arrive, a step lasts a step.
	x := p.Pos.X
	for range 50 {
		f.Input("a", Input{T: "mv", X: 1, At: tick})
	}
	f.Step(tick)
	if moved := p.Pos.X - x; moved > p.speed*tick+1e-9 {
		t.Errorf("flooding inputs moved the player %v, want at most %v", moved, p.speed*tick)
	}
}

func TestRollTravelsItsDistance(t *testing.T) {
	for _, at := range []float64{0, 0.013, 0.031, tick} {
		f := newFight(t, "beowolf")
		f.Join(fighter("a", "ruby"))
		p := f.players["a"]
		p.Pos = vec{100, 320}
		f.Input("a", Input{T: "mv", FX: 1, At: at})
		f.Input("a", Input{T: "roll", At: at})
		for range 8 {
			f.Step(tick)
		}
		if d := p.Pos.X - 100; math.Abs(d-rollDistance) > 1e-6 {
			t.Errorf("a roll %v s into a step went %v, want %v", at, d, rollDistance)
		}
	}
}

// A skill pressed a hair early counts, but never buys an extra one.
func TestCooldownGrace(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	p := f.players["a"]
	p.cds[0] = 0.04
	f.Input("a", Input{T: "sk", FX: 1})
	if want := 0.04 + p.Skills[0].Cooldown; p.cds[0] != want {
		t.Errorf("cooldown %v after an early press, want %v", p.cds[0], want)
	}
}

func TestSetPoolKeepsDamageInFlight(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 900})
	f.dealtSince["a"] = 500
	f.SetPool(20000, 7000)
	if f.boss.HP != 12500 {
		t.Errorf("boss hp %v, want 12500: 500 were dealt during the flush", f.boss.HP)
	}
}

// The boss falls with its pack still up: the room is cleared with it, and a run
// rebuilt from that row is won, so it can still be paid.
func TestWonRunSurvivesARejoin(t *testing.T) {
	r := newRun(t)
	enterRoomByAnyDoor(t, r, r.floor.Boss)
	for _, e := range r.liveEnemies() {
		if e.Behavior == "boss" {
			r.callCreep(e, e.Pos.add(vec{90, 0}))
			r.killEnemy(e)
		}
	}
	st := r.State()
	if again := NewRun(fighter("p", "ruby"), r.floor, &st); !again.Won() {
		t.Error("the rebuilt run is not won")
	}
}

// The room and the minimap go out when they change, and only then.
func TestViewSentOnChange(t *testing.T) {
	r := newRun(t)
	r.Step(tick)
	if r.viewNew {
		t.Error("a quiet step sent the room again")
	}
	enterRoomByAnyDoor(t, r, r.floor.Boss)
	r.Step(tick)
	if !r.viewNew || !r.Keep() || !strings.Contains(string(r.Snapshot("p")), `"view":{"room"`) {
		t.Error("a new room was not sent")
	}
}

func TestOutboxKeepsWhatMatters(t *testing.T) {
	o := outbox{ready: make(chan struct{}, 1)}
	add := func(s string, snapshot, stale bool) bool { return o.add(outMsg{[]byte(s), stale}, snapshot) }
	add("s1", true, true)
	add("s2", true, true)
	add("s3 with a hit", true, false)
	add("s4", true, true)
	add("roster", false, false)
	add("s5", true, true)
	add("s6", true, true)
	var got []string
	for _, m := range o.take() {
		got = append(got, string(m.data))
	}
	if want := "s3 with a hit,s4,roster,s6"; strings.Join(got, ",") != want {
		t.Errorf("queue %v, want %s", got, want)
	}
	for i := range clientBuffer {
		if !add("e", false, false) {
			t.Fatalf("message %d refused", i)
		}
	}
	if add("e", false, false) {
		t.Error("a client this far behind still counts as keeping up")
	}
}

// A store that hangs does not hold the fight up.
func TestSlowStoreKeepsTicking(t *testing.T) {
	ht := newHubServer(t, HubOptions{})
	startRun(t, ht)
	slow := make(chan struct{})
	t.Cleanup(func() { close(slow) }) // before the hub stops: it waits for the save
	ht.store.slow = slow
	c := ht.dialDungeonRun(t, "s1")
	readWelcome(t, c)
	start := time.Now()
	for range 10 {
		readDungeonSnapshot(t, c)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("10 snapshots took %v with a save hanging", d)
	}
}

// A payout the database refuses at first still goes through.
func TestFinishRetries(t *testing.T) {
	old := storeRetries
	storeRetries = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { storeRetries = old })
	ht := newHubServer(t, HubOptions{EndScreen: 50 * time.Millisecond})
	run := startRun(t, ht)
	ht.store.finishFails = 2
	ht.store.setFinishReward(&dungeons.Reward{Liens: 7})
	c := ht.dialDungeonRun(t, "s1")
	readWelcome(t, c)
	rm := runRoom(t, ht, run.ID)
	rm.mu.Lock()
	rm.mode.(*dungeonMode).run.phase = "won"
	rm.mu.Unlock()
	if end := readDungeonEnd(t, c); end.Liens != 7 {
		t.Errorf("end screen pays %d Liens, want 7", end.Liens)
	}
}

// TestCollisionFixture writes what the client's collision must agree with:
// www/src/lib/dungeon/collide.test.ts replays the same circles. A room with
// every kind of tile, circles all over it, one Grimm in the way.
func TestCollisionFixture(t *testing.T) {
	type point [2]float64
	type fixture struct {
		Rows    []string   `json:"rows"`
		Radius  float64    `json:"r"`
		Bodies  []point    `json:"bodies"`
		BodyR   float64    `json:"bodyR"`
		From    []point    `json:"from"`
		Open    []point    `json:"open"`
		Locked  []point    `json:"locked"`
		Arena   []point    `json:"arena"`
		Pillars []circle   `json:"pillars"`
		World   [3]float64 `json:"world"`
	}
	rows := []string{
		"#######D#######",
		"#.....~.~.....#",
		"#..P..~~~..P..#",
		"#.PP.......PP.#",
		"D...^.....^...X",
		"#..d..~~~..d..#",
		"#..P..~.~..P..#",
		"#.............#",
		"#######D#######",
	}
	fx := fixture{Rows: rows, Radius: playerRadius, Bodies: []point{{480, 288}, {300, 420}}, BodyR: 30, Pillars: pillars, World: [3]float64{worldW, worldH, wall}}
	grid := NewGrid(len(rows[0]), len(rows))
	for y, row := range rows {
		for x := range len(row) {
			switch row[x] {
			case 'D':
				grid.Set(x, y, TileDoor)
			case 'X':
				grid.Set(x, y, TileCracked)
			default:
				grid.Set(x, y, tileFor(row[x]))
			}
		}
	}
	w := newWorld(1, grid, nil)
	for i, b := range fx.Bodies {
		w.enemies = append(w.enemies, &enemy{ID: i, Pos: vec{b[0], b[1]}, R: fx.BodyR})
	}
	at := func(p vec) point {
		p = w.collide(p, playerRadius)
		return point{math.Round(p.X*1000) / 1000, math.Round(p.Y*1000) / 1000}
	}
	for y := 7.0; y < 576; y += 23 {
		for x := 5.0; x < 960; x += 29 {
			p := vec{x, y}
			fx.From = append(fx.From, point{x, y})
			w.solids, grid.Locked = grid, false
			fx.Open = append(fx.Open, at(p))
			grid.Locked = true
			fx.Locked = append(fx.Locked, at(p))
			w.solids = arenaFloor{}
			fx.Arena = append(fx.Arena, at(p))
		}
	}
	b, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	rulebook.CheckString(t, "collision", string(b)+"\n")
}
