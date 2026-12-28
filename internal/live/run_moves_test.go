package live

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// moveWorld puts one player in front of one Grimm of a kind, with nothing
// but its signature to use.
func moveWorld(t *testing.T, id string, dist float64) (*Run, *player, *enemy) {
	t.Helper()
	loadCards(t)
	r := NewRun(fighter("p", "ruby"), dungeons.Generate(3), nil) // start-empty-1
	p := r.players["p"]
	def := grimmDef(id)
	if def == nil {
		t.Fatalf("no Grimm %q", id)
	}
	e := r.spawnGrimm(def, cards.BodyOf(def), vec{300, 288}, false)
	e.wake = 0
	p.Pos = vec{300 + dist, 288}
	return r, p, e
}

func lostBy(p *player) float64 { return p.MaxHP + p.MaxAura - p.HP - p.Aura }

// Every Grimm's signature hurts a player who stands still, and none of them
// leaves its Grimm stuck winding up.
func TestSignaturesLand(t *testing.T) {
	for id, kind := range grimmKinds {
		t.Run(id, func(t *testing.T) {
			dist := min(kind.move.far-10, max(kind.move.near+30, 55))
			r, p, e := moveWorld(t, id, dist)
			if !r.useSignature(e) {
				t.Fatalf("%s was not used at %.0f px", kind.move.name, dist)
			}
			for range 60 {
				r.Step(tick)
				if lostBy(p) > 0 {
					break
				}
			}
			if lostBy(p) <= 0 {
				t.Errorf("%s never landed", kind.move.name)
			}
			for range 100 {
				if e.dead || (e.state == "idle" && e.charge == nil && !e.under) {
					return
				}
				p.Pos = vec{800, 480} // out of the way
				r.Step(tick)
			}
			if e.state == "wind" && !r.winding(e) {
				t.Errorf("stuck winding up after %s", kind.move.name)
			}
		})
	}
}

// Every Grimm card has a signature: a new one must get its own.
func TestEveryGrimmHasAKind(t *testing.T) {
	loadCards(t)
	for _, id := range dungeonGrimm(func(*cards.Card) bool { return true }) {
		if grimmKinds[id].move == nil {
			t.Errorf("%s has no signature move", id)
		}
	}
}

func TestStaggerCallsOffTheAttack(t *testing.T) {
	r, _, e := moveWorld(t, "beowolf", 200)
	r.useSignature(e)
	r.stagger(e, poiseLimit/2, vec{})
	if e.reel > 0 || !r.winding(e) {
		t.Fatal("half the limit already staggered it")
	}
	r.stagger(e, poiseLimit/2, vec{})
	if e.reel <= 0 || r.winding(e) || e.charge != nil {
		t.Fatal("the attack was not called off")
	}
	r.stagger(e, 10*poiseLimit, vec{})
	if e.poise != 0 {
		t.Error("a reeling Grimm took more stagger")
	}
	r2, _, boss := moveWorld(t, "beowolf", 200)
	boss.Behavior = "boss"
	r2.stagger(boss, 10*poiseLimit, vec{100, 0})
	if boss.reel > 0 || boss.Pos.X != 300 {
		t.Error("a boss was staggered or pushed")
	}
}

func TestCreepBurstsOnceAndClears(t *testing.T) {
	r, p, e := moveWorld(t, "creep", 50)
	r.useSignature(e)
	for range 30 {
		r.Step(tick)
	}
	if !e.dead || lostBy(p) <= 0 {
		t.Errorf("dead=%v lost=%v, want a dead Creep and a hurt player", e.dead, lostBy(p))
	}
	if len(r.loot) != 0 {
		t.Error("a called Creep dropped loot")
	}
}

func TestBurrowedIsOutOfReach(t *testing.T) {
	r, p, e := moveWorld(t, "centinel", 150)
	r.useSignature(e)
	p.charge = semblanceFull
	p.Pos = vec{340, 288}
	r.Input("p", Input{T: "sem"})
	if e.HP != e.MaxHP {
		t.Error("a burrowed Centinel was hurt")
	}
	for range 25 {
		r.Step(tick)
	}
	if e.under || e.Pos.dist(vec{450, 288}) > 40 {
		t.Errorf("under=%v at %v, want it up where the player stood", e.under, e.Pos)
	}
}

func TestScreamDrainsAuraUnlessRolling(t *testing.T) {
	for _, rolling := range []bool{false, true} {
		r, p, e := moveWorld(t, "apathy", 80)
		r.useSignature(e)
		r.teles[0].T = tick / 2
		if rolling {
			p.motion = &motion{dir: vec{1, 0}, total: 1, invuln: true, hit: true}
		}
		r.stepTelegraphs(tick)
		if drained := p.Aura < p.MaxAura/2; drained == rolling {
			t.Errorf("rolling=%v: aura %v of %v", rolling, p.Aura, p.MaxAura)
		}
	}
}

func TestBossRagesOnceAtHalfHealth(t *testing.T) {
	r, _, b := moveWorld(t, "beowolf", 300)
	b.Behavior = "boss"
	r.stepRage()
	if b.raging {
		t.Fatal("raged at full health")
	}
	b.HP = b.MaxHP / 2
	r.stepRage()
	r.stepRage()
	if n := len(r.liveEnemies()); !b.raging || n != 1+ragePack {
		t.Errorf("raging=%v with %d Grimm, want %d", b.raging, n, 1+ragePack)
	}
	r.level, b.raging = 1, false
	r.stepRage()
	if n := len(r.liveEnemies()); n != 1+ragePack {
		t.Errorf("a new card's boss called a pack: %d Grimm", n)
	}
}

func TestWyvernCallsTwoAtMost(t *testing.T) {
	r, _, e := moveWorld(t, "wyvern", 300)
	for range 5 {
		e.moveCD, e.timer, e.state = 0, 0, "idle"
		r.useSignature(e)
		for range 25 {
			r.stepTelegraphs(tick)
		}
	}
	if n := len(r.liveEnemies()); n != 1+maxSpawned {
		t.Errorf("%d Grimm, want the Wyvern and %d Creeps", n, maxSpawned)
	}
}

func TestPierceAndSpread(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]
	p.Pos = vec{480, 400}
	near := testEnemy(t, w, 101, "beast", 10, 480, 300)
	far := testEnemy(t, w, 102, "beast", 10, 480, 120)
	p.Skills = []skill{
		{Kind: cards.SkillRanged, Shape: cards.ShapePierce, Power: 50, Cooldown: 1},
		{Kind: cards.SkillRanged, Shape: cards.ShapeSpread, Power: 50, Cooldown: 1},
	}
	p.cds = make([]float64, 2)
	w.Input("p", Input{T: "sk", I: 0, FY: -1})
	w.stepProjectiles(tick)
	for range 20 {
		w.stepProjectiles(tick)
	}
	if near.HP == near.MaxHP || far.HP == far.MaxHP {
		t.Error("the piercing shot stopped at the first Grimm")
	}
	w.Input("p", Input{T: "sk", I: 1, FY: -1})
	if len(w.projs) != 3 {
		t.Errorf("%d pellets, want 3", len(w.projs))
	}
}
