package live

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

const tick = 1.0 / tickRate

func loadCards(t *testing.T) {
	t.Helper()
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	cards.Cards = cs
}

// fighter builds a level 20, IV 70, rarity 2 fighter, the practice defaults.
func fighter(id, cardID string) Fighter {
	def := cards.Cards[cardID]
	if def == nil {
		panic("unknown card " + cardID)
	}
	return Fighter{PlayerID: id, Name: id, Card: def, Level: 20, IV: 70, Rarity: 2}
}

func newFight(t *testing.T, bossCard string) *Fight {
	t.Helper()
	loadCards(t)
	return NewFight(fighter("boss", bossCard), Options{Seed: 42, Practice: true})
}

func stepFor(f *Fight, seconds float64) {
	n := int(math.Round(seconds / tick))
	for i := 0; i < n; i++ {
		f.Step(tick)
	}
}

// recorded steps a fight while accumulating the events of every step, since
// each Step clears the events of the previous one.
type recorded struct {
	f   *Fight
	all []event
}

func (r *recorded) stepFor(seconds float64) {
	n := int(math.Round(seconds / tick))
	for i := 0; i < n; i++ {
		r.f.Step(tick)
		r.all = append(r.all, r.f.events...)
	}
}

func (r *recorded) count(kind string, id int) int {
	n := 0
	for _, e := range r.all {
		if e.K == kind && (id == 0 || e.ID == id) {
			n++
		}
	}
	return n
}

func countEvent(f *Fight, kind string, id int) int {
	n := 0
	for _, e := range f.events {
		if e.K == kind && (id == 0 || e.ID == id) {
			n++
		}
	}
	return n
}

func finite(v vec) bool {
	return v.finite()
}

func TestJoinUsesCardStats(t *testing.T) {
	f := newFight(t, "beowolf")
	def := cards.Cards["ruby"]
	id, rejoined := f.Join(Fighter{PlayerID: "p", Name: "P", Card: def, Level: 37, IV: 82.5, Rarity: 3})
	if rejoined {
		t.Fatal("first join reported as a rejoin")
	}
	p := f.players["p"]
	if p == nil || p.ID != id {
		t.Fatalf("joined player not found (id %d)", id)
	}
	want := float64(cards.ComputeStats(def, 37, 82.5, 3, 0).Health)
	if p.MaxHP != want {
		t.Errorf("max health %v, want %v", p.MaxHP, want)
	}
}

func TestTelegraphHitsOnlyInside(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	f.Join(fighter("b", "ruby"))
	pa, pb := f.players["a"], f.players["b"]
	pa.Pos, pb.Pos = vec{400, 400}, vec{400, 100}
	f.tele(f.boss, &telegraph{Kind: "circle", X: 400, Y: 400, R: 30, Total: 0.5, mult: 5})
	stepFor(f, 0.55)
	if pa.HP >= pa.MaxHP || pa.Aura >= pa.MaxAura {
		t.Errorf("player A took no damage: hp %v/%v aura %v/%v", pa.HP, pa.MaxHP, pa.Aura, pa.MaxAura)
	}
	if pb.HP != pb.MaxHP || pb.Aura != pb.MaxAura {
		t.Errorf("player B was hit: hp %v/%v aura %v/%v", pb.HP, pb.MaxHP, pb.Aura, pb.MaxAura)
	}
}

func TestRollDodges(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	f.Join(fighter("b", "ruby"))
	pa, pb := f.players["a"], f.players["b"]
	pa.Pos, pb.Pos = vec{400, 400}, vec{400, 100}
	f.tele(f.boss, &telegraph{Kind: "circle", X: 400, Y: 400, R: 30, Total: 0.5, mult: 5})
	stepFor(f, 0.45)
	f.Input("a", Input{T: "roll"})
	if pa.motion == nil || !pa.motion.invuln {
		t.Fatal("roll did not grant invulnerability")
	}
	stepFor(f, 0.1)
	if pa.HP != pa.MaxHP || pa.Aura != pa.MaxAura {
		t.Errorf("roll did not dodge: hp %v/%v aura %v/%v", pa.HP, pa.MaxHP, pa.Aura, pa.MaxAura)
	}
	if pb.HP != pb.MaxHP || pb.Aura != pb.MaxAura {
		t.Errorf("player B was hit: hp %v/%v aura %v/%v", pb.HP, pb.MaxHP, pb.Aura, pb.MaxAura)
	}
}

func TestKnockoutRespawn(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	pa.Pos = vec{480, 320}
	f.hurtPlayer(pa, 1e9)
	if pa.down != knockoutTime {
		t.Fatalf("down timer %v, want %v", pa.down, knockoutTime)
	}
	before := pa.Pos
	f.Input("a", Input{T: "mv", X: 1, Y: 0})
	f.Input("a", Input{T: "sk", I: 0, FX: 0, FY: 1})
	f.Step(tick)
	if pa.Pos != before {
		t.Errorf("downed player moved: %v → %v", before, pa.Pos)
	}
	if n := countEvent(f, "slash", pa.ID) + countEvent(f, "hit", pa.ID); n != 0 {
		t.Errorf("downed player's skill fired %d events", n)
	}
	stepFor(f, knockoutTime+2*tick)
	if pa.down > 0 {
		t.Fatalf("still down after %.1f s", knockoutTime+2*tick)
	}
	if pa.HP != pa.MaxHP*0.6 {
		t.Errorf("respawn health %v, want %v", pa.HP, pa.MaxHP*0.6)
	}
}

func TestChargeHitsOncePerPlayer(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	f.boss.Pos = vec{300, 320}
	pa.Pos = vec{500, 320}
	f.boss.charge = &motion{dir: vec{1, 0}, total: 0.3, dist: 300, hits: map[int]bool{}}
	r := &recorded{f: f}
	r.stepFor(0.35)
	if n := r.count("hurt", pa.ID); n != 1 {
		t.Errorf("player A hurt %d times by the charge, want 1", n)
	}
	if pa.Aura >= pa.MaxAura {
		t.Errorf("the charge dealt no damage: aura %v/%v", pa.Aura, pa.MaxAura)
	}
}

func TestSkillCooldownEnforced(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	f.boss.Pos = vec{480, 320}
	pa.Pos = vec{480, 250}
	sk := Input{T: "sk", I: 0, FX: 0, FY: 1}
	f.Input("a", sk)
	if pa.cds[0] <= 0 {
		t.Fatal("first skill set no cooldown")
	}
	if n := countEvent(f, "hit", pa.ID); n != 1 {
		t.Fatalf("first skill hit %d times, want 1", n)
	}
	f.events = nil
	f.Step(tick)
	f.Step(tick)
	f.Input("a", sk)
	if n := countEvent(f, "hit", pa.ID); n != 0 {
		t.Errorf("second skill 0.1 s later hit %d times, want 0", n)
	}
}

func TestInputsSanitised(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	pa.Pos = vec{560, 320}
	nan := math.NaN()
	f.Input("a", Input{T: "mv", X: nan, Y: nan})
	f.Step(tick)
	if !finite(pa.Pos) {
		t.Fatal("NaN input moved the player to a non-finite position")
	}
	f.Input("a", Input{T: "mv", X: 1e9, Y: 1e9})
	f.Input("a", Input{T: "sk", I: 99})
	f.Input("a", Input{T: "sk", I: -1})
	f.Input("a", Input{T: "mv", X: 1e9, Y: 0})
	f.Input("a", Input{T: "mv", X: 0, Y: 0, FX: nan, FY: nan})
	if !finite(pa.Face) {
		t.Fatal("NaN aim accepted")
	}
	start := pa.Pos
	for i := 0; i < tickRate; i++ {
		f.Step(tick)
	}
	if !finite(pa.Pos) {
		t.Fatal("position not finite after hostile inputs")
	}
	traveled := pa.Pos.sub(start).len()
	if traveled > pa.speed+1 {
		t.Errorf("traveled %.1f px in 1 s, speed limit %.1f px/s", traveled, pa.speed+1)
	}
}

func TestRejoinKeepsState(t *testing.T) {
	f := newFight(t, "beowolf")
	id, rejoined := f.Join(fighter("p", "ruby"))
	if rejoined {
		t.Fatal("unexpected rejoin")
	}
	p := f.players["p"]
	f.boss.Pos = vec{480, 320}
	p.Pos = vec{480, 250}
	f.Input("p", Input{T: "sk", I: 0, FX: 0, FY: 1})
	f.Step(tick)
	dealt, hp, cd := p.dealt, p.HP, p.cds[0]
	if dealt <= 0 {
		t.Fatalf("no damage dealt: %v", dealt)
	}
	f.Leave("p")
	if f.Players() != 0 {
		t.Fatal("left player still counted")
	}
	id2, rejoined := f.Join(fighter("p", "ruby"))
	if !rejoined {
		t.Fatal("rejoin not reported")
	}
	if id2 != id {
		t.Errorf("rejoin changed the player id: %d → %d", id, id2)
	}
	p2 := f.players["p"]
	if p2.dealt != dealt {
		t.Errorf("damage dealt reset on rejoin: %v, want %v", p2.dealt, dealt)
	}
	if p2.cds[0] != cd {
		t.Errorf("cooldown reset on rejoin: %v, want %v", p2.cds[0], cd)
	}
	if p2.HP != hp {
		t.Errorf("health reset on rejoin: %v, want %v", p2.HP, hp)
	}
}

func TestPracticePoolGrowsOnFirstDamage(t *testing.T) {
	f := newFight(t, "beowolf")
	for _, id := range []string{"a", "b", "c"} {
		f.Join(fighter(id, "ruby"))
	}
	f.boss.Pos = vec{480, 320}
	hit := func(id string) {
		p := f.players[id]
		p.Pos = vec{480, 250}
		f.Input(id, Input{T: "sk", I: 0, FX: 0, FY: 1})
		f.events = nil
	}
	hit("a")
	if f.boss.MaxHP != bossBaseHP {
		t.Errorf("pool after one hitter: %v, want %v", f.boss.MaxHP, bossBaseHP)
	}
	hit("b")
	if f.boss.MaxHP != bossBaseHP+bossHPPerPlayer {
		t.Errorf("pool after a second hitter: %v, want %v", f.boss.MaxHP, bossBaseHP+bossHPPerPlayer)
	}
	hit("c")
	if f.boss.MaxHP != bossBaseHP+2*bossHPPerPlayer {
		t.Errorf("pool after a third hitter: %v, want %v", f.boss.MaxHP, bossBaseHP+2*bossHPPerPlayer)
	}
	f.Leave("a")
	f.Leave("b")
	if f.boss.MaxHP != bossBaseHP+2*bossHPPerPlayer {
		t.Errorf("pool shrank on leave: %v", f.boss.MaxHP)
	}
}

func TestPracticeRoundCycles(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	f.hitEnemy(pa, f.boss, 1e9)
	if f.phase != "won" {
		t.Fatalf("phase %q, want won", f.phase)
	}
	if f.boss.HP != 0 {
		t.Errorf("boss hp %v after the kill", f.boss.HP)
	}
	stepFor(f, endScreenTime+2*tick)
	if f.phase != "fight" {
		t.Fatalf("phase %q after the end screen, want fight", f.phase)
	}
	if f.boss.HP != f.boss.MaxHP {
		t.Errorf("new round boss hp %v/%v, want full", f.boss.HP, f.boss.MaxHP)
	}
	def := cards.Cards[f.boss.Card]
	if def == nil || def.Type != cards.CardTypeGrimm || len(def.Attacks) == 0 {
		t.Errorf("new round boss %q is not a Grimm with attacks", f.boss.Card)
	}
}

func TestSnapshotThrottlesFarPlayersInBigFights(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("v", "ruby"))
	f.players["v"].Pos = vec{100, 320}
	const farN = 20
	for i := 0; i < 29; i++ {
		f.Join(fighter(fmt.Sprintf("p%d", i), "ruby"))
	}
	for i := 0; i < farN; i++ {
		f.players[fmt.Sprintf("p%d", i)].Pos = vec{900, 320}
	}
	for i := farN; i < 29; i++ {
		f.players[fmt.Sprintf("p%d", i)].Pos = vec{200, 320}
	}
	if f.Players() != 30 {
		t.Fatalf("%d players, want 30", f.Players())
	}
	seen := map[int]int{}
	for s := 0; s < 4; s++ {
		f.Step(tick)
		var snap struct {
			Ps []struct {
				ID int `json:"id"`
			} `json:"p"`
		}
		if err := json.Unmarshal(f.Snapshot("v"), &snap); err != nil {
			t.Fatal(err)
		}
		inSnap := map[int]bool{}
		for _, p := range snap.Ps {
			inSnap[p.ID] = true
		}
		for i := 0; i < farN; i++ {
			if inSnap[f.players[fmt.Sprintf("p%d", i)].ID] {
				seen[i]++
			}
		}
		for i := farN; i < 29; i++ {
			if !inSnap[f.players[fmt.Sprintf("p%d", i)].ID] {
				t.Errorf("close player p%d missing from snapshot %d", i, s)
			}
		}
		if !inSnap[f.players["v"].ID] {
			t.Errorf("viewer missing from snapshot %d", s)
		}
	}
	for i := 0; i < farN; i++ {
		if seen[i] != 1 {
			t.Errorf("far player p%d in %d of 4 snapshots, want 1", i, seen[i])
		}
	}

	// With 10 players everyone is in every snapshot.
	f2 := newFight(t, "beowolf")
	f2.Join(fighter("v", "ruby"))
	f2.players["v"].Pos = vec{100, 320}
	for i := 0; i < 9; i++ {
		f2.Join(fighter(fmt.Sprintf("p%d", i), "ruby"))
	}
	for i := 0; i < 9; i++ {
		f2.players[fmt.Sprintf("p%d", i)].Pos = vec{900, 320}
	}
	for s := 0; s < 4; s++ {
		f2.Step(tick)
		var snap struct {
			Ps []struct {
				ID int `json:"id"`
			} `json:"p"`
		}
		if err := json.Unmarshal(f2.Snapshot("v"), &snap); err != nil {
			t.Fatal(err)
		}
		if len(snap.Ps) != 10 {
			t.Errorf("snapshot %d has %d players, want 10", s, len(snap.Ps))
		}
	}
}

func TestDamageSince(t *testing.T) {
	f := newFight(t, "beowolf")
	f.Join(fighter("a", "ruby"))
	pa := f.players["a"]
	f.boss.Pos = vec{480, 320}
	pa.Pos = vec{480, 250}
	f.Input("a", Input{T: "sk", I: 0, FX: 0, FY: 1})
	d := f.DamageSince()
	if d["a"] <= 0 {
		t.Errorf("damage since reports %v for a, want positive", d["a"])
	}
	if again := f.DamageSince(); len(again) != 0 {
		t.Errorf("damage since did not reset: %v", again)
	}
}

// --- arena mode ----------------------------------------------------------

// arenaFight builds a fight with the given pool: arena mode. The boss is a
// beowolf, like the practice tests.
func arenaFight(t *testing.T, pool *Pool) *Fight {
	t.Helper()
	loadCards(t)
	return NewFight(fighter("boss", "beowolf"), Options{Seed: 42, Pool: pool})
}

// hitOnce sends player id's first skill at the boss, then drops the events,
// like the practice pool test.
func hitOnce(t *testing.T, f *Fight, id string) {
	t.Helper()
	p := f.players[id]
	if p == nil {
		t.Fatalf("player %s did not join", id)
	}
	f.boss.Pos = vec{480, 320}
	p.Pos = vec{480, 250}
	f.Input(id, Input{T: "sk", I: 0, FX: 0, FY: 1})
	f.events = nil
}

func TestArenaPoolFromOptions(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: 20000, Dealt: 5000, TimeLeft: 900})
	if f.boss.MaxHP != 20000 {
		t.Errorf("boss max hp %v, want 20000", f.boss.MaxHP)
	}
	if f.boss.HP != 15000 {
		t.Errorf("boss hp %v, want 15000 (20000 − 5000)", f.boss.HP)
	}
	if f.timeLeft != 900 {
		t.Errorf("time left %v, want 900 from the pool", f.timeLeft)
	}
	if f.Over() {
		t.Error("a fresh arena fight reports over")
	}
}

func TestArenaGrowthOnlyNewHitters(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, Hitters: []string{"a"}, TimeLeft: 900})
	f.Join(fighter("a", "ruby"))
	f.Join(fighter("b", "ruby"))
	hitOnce(t, f, "a")
	if g := f.TakeGrowth(); g != 0 {
		t.Errorf("a's re-hit grew the pool %d times, want 0", g)
	}
	hitOnce(t, f, "b")
	if g := f.TakeGrowth(); g != 1 {
		t.Errorf("a new hitter grew the pool %d times, want 1", g)
	}
	if g := f.TakeGrowth(); g != 0 {
		t.Errorf("TakeGrowth did not reset: %d", g)
	}
}

func TestArenaFirstHitterNoGrowth(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 900})
	f.Join(fighter("a", "ruby"))
	hitOnce(t, f, "a")
	if g := f.TakeGrowth(); g != 0 {
		t.Errorf("the arena's first hitter grew the pool %d times, want 0", g)
	}
}

func TestArenaClockStopsDamage(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 1.5})
	f.Join(fighter("a", "ruby"))
	hitOnce(t, f, "a")
	if d := f.DamageSince(); d["a"] <= 0 {
		t.Fatalf("damage before the deadline not counted: %v", d)
	}
	stepFor(f, 1.6)
	if f.phase != "lost" {
		t.Fatalf("phase %q after the clock ran out, want lost", f.phase)
	}
	if !f.Over() {
		t.Error("Over() false after the clock ran out")
	}
	f.Input("a", Input{T: "sk", I: 0, FX: 0, FY: 1})
	f.Step(tick)
	if n := countEvent(f, "hit", f.players["a"].ID); n != 0 {
		t.Errorf("input after the deadline hit %d times, want 0", n)
	}
	if d := f.DamageSince(); len(d) != 0 {
		t.Errorf("damage after the deadline: %v", d)
	}
}

func TestArenaNoResetAfterEnd(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 900})
	f.End(true)
	if f.phase != "won" {
		t.Fatalf("phase %q after End(true), want won", f.phase)
	}
	if !f.Over() {
		t.Error("Over() false after End(true)")
	}
	if len(f.teles) != 0 {
		t.Errorf("%d telegraphs left after End", len(f.teles))
	}
	stepFor(f, 10)
	if f.phase != "won" {
		t.Errorf("phase %q after 10 s, want still won", f.phase)
	}
}

func TestArenaRebuildKeepsHitters(t *testing.T) {
	f := arenaFight(t, &Pool{
		MaxHP: bossBaseHP + bossHPPerPlayer, Dealt: 150,
		Hitters: []string{"a", "b"}, TimeLeft: 900,
	})
	f.Join(fighter("a", "ruby"))
	f.Join(fighter("b", "ruby"))
	hitOnce(t, f, "a")
	hitOnce(t, f, "b")
	if g := f.TakeGrowth(); g != 0 {
		t.Errorf("past hitters grew the rebuilt pool %d times, want 0", g)
	}
}

func TestSetPool(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 900})
	f.SetPool(20000, 7000)
	if f.boss.MaxHP != 20000 || f.boss.HP != 13000 {
		t.Errorf("pool after SetPool: %v/%v, want 20000/13000", f.boss.HP, f.boss.MaxHP)
	}
	if f.phase != "fight" {
		t.Errorf("SetPool changed the phase to %q", f.phase)
	}
	f.SetPool(20000, 25000)
	if f.boss.HP != 0 {
		t.Errorf("boss hp %v after SetPool past the pool, want 0", f.boss.HP)
	}
	if f.phase != "fight" {
		t.Errorf("SetPool changed the phase to %q", f.phase)
	}
}

func TestDamageSinceKeepsRemainder(t *testing.T) {
	f := arenaFight(t, &Pool{MaxHP: bossBaseHP, TimeLeft: 900})
	f.dealtSince["a"] += 10.6
	if d := f.DamageSince(); d["a"] != 10 {
		t.Errorf("first call reported %d, want 10", d["a"])
	}
	f.dealtSince["a"] += 10.6
	if d := f.DamageSince(); d["a"] != 11 {
		t.Errorf("second call reported %d, want 11 (10.6 + 10.6 + 0.6 kept)", d["a"])
	}
	if d := f.DamageSince(); len(d) != 0 {
		t.Errorf("damage since did not reset: %v", d)
	}
}

func TestInputEventsReachNextSnapshot(t *testing.T) {
	f := newFight(t, "beowolf")
	id, _ := f.Join(fighter("a", "ruby"))
	f.Step(tick)
	// The hub snapshots after each step; an input lands between two steps.
	f.Input("a", Input{T: "roll"})
	f.Step(tick)
	if countEvent(f, "roll", id) != 1 {
		t.Fatalf("the roll raised between two steps did not reach the next snapshot")
	}
	f.Step(tick)
	if countEvent(f, "roll", id) != 0 {
		t.Fatalf("the roll was sent twice")
	}
}

func TestArenaEmptyPoolWaitsForDatabase(t *testing.T) {
	loadCards(t)
	f := NewFight(fighter("boss", "beowolf"), Options{Seed: 1, Pool: &Pool{MaxHP: 1, TimeLeft: 60}})
	f.Join(fighter("a", "ruby"))
	f.boss.HP = 0.5
	f.hitEnemy(f.players["a"], f.boss, 1000)
	if !f.PoolEmpty() || f.Over() {
		t.Fatalf("empty pool: PoolEmpty %v, Over %v; want true, false", f.PoolEmpty(), f.Over())
	}
	f.hitEnemy(f.players["a"], f.boss, 1000)
	if len(f.DamageSince()) == 0 {
		t.Fatal("damage at an empty pool must keep counting until the database decides")
	}
	f.End(true)
	if !f.Over() {
		t.Fatal("End(true) did not end the arena fight")
	}
}

// An arena boss at an empty pool still takes real hits until the database
// decides the win: the last hits must count.
func TestArenaEmptyPoolStillTakesRealHits(t *testing.T) {
	loadCards(t)
	f := NewFight(fighter("boss", "beowolf"), Options{Seed: 1, Pool: &Pool{MaxHP: 1, TimeLeft: 60}})
	f.Join(fighter("a", "ruby"))
	f.boss.HP = 0
	f.boss.wake = 100
	pa := f.players["a"]
	pa.Pos = f.boss.Pos.add(vec{0, f.boss.R + 20})
	f.Input("a", Input{T: "sk", I: 0, FX: 0, FY: -1})
	stepFor(f, 0.5)
	if len(f.DamageSince()) == 0 {
		t.Fatal("a hit on the boss at an empty pool did not count")
	}
}
