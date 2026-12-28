package live

import (
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// recordingRules is a tiny rules implementation for the world tests: it
// can be told whether combat is live and records every playerDown call.
type recordingRules struct {
	live     bool
	downs    int
	lastDown *player
}

func (r *recordingRules) fighting() bool { return r.live }

func (r *recordingRules) beforeHit(p *player, e *enemy) {}

func (r *recordingRules) afterHit(p *player, e *enemy, dmg float64) {}

func (r *recordingRules) playerDown(p *player) {
	r.downs++
	r.lastDown = p
}

func (r *recordingRules) spawnPoint(p *player) vec { return vec{worldW / 2, worldH / 2} }

// newTestWorld builds a World over the arena floor with the recording
// rules, fighting on.
func newTestWorld(t *testing.T) (*World, *recordingRules) {
	t.Helper()
	loadCards(t)
	w := newWorld(1, arenaFloor{}, nil)
	r := &recordingRules{live: true}
	w.rules = r
	return w, r
}

// testEnemy adds a static enemy at x, y: full health, the given damage,
// no behaviour (the dungeon behaviours come later), so stepCombat never
// moves or attacks with it.
func testEnemy(t *testing.T, w *World, id int, body string, damage float64, x, y float64) *enemy {
	t.Helper()
	e := newEnemy(id, &cards.Card{ID: "testgrim", Name: "Test Grimm", Type: cards.CardTypeGrimm, Look: &cards.Look{Body: body}}, 20, 70, 2, "")
	if e.R == 0 {
		t.Fatalf("enemy body %q has no radius", body)
	}
	e.damage = damage
	e.MaxHP, e.HP = 1000, 1000
	e.Pos = vec{x, y}
	w.enemies = append(w.enemies, e)
	return e
}

func TestMeleeHitsEveryEnemyInArc(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]
	p.Pos = vec{480, 400}
	p.Face = vec{0, -1}
	// Two enemies 40 px in front of the player, one directly behind.
	a := testEnemy(t, w, 1, "beast", 10, 440, 360)
	b := testEnemy(t, w, 2, "beast", 10, 520, 360)
	behind := testEnemy(t, w, 3, "beast", 10, 480, 460)

	w.Input("p", Input{T: "sk", I: 0, FX: 0, FY: -1})

	if a.HP >= a.MaxHP || b.HP >= b.MaxHP {
		t.Errorf("the enemies in front were not both hurt: a %v/%v b %v/%v", a.HP, a.MaxHP, b.HP, b.MaxHP)
	}
	if behind.HP != behind.MaxHP {
		t.Errorf("the enemy behind was hurt: %v/%v", behind.HP, behind.MaxHP)
	}
	if p.cds[0] <= 0 {
		t.Error("the melee skill set no cooldown")
	}
}

func TestProjectileHitsFirstEnemyOnly(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]
	p.Pos = vec{480, 400}
	p.Face = vec{0, -1}
	near := testEnemy(t, w, 1, "beast", 10, 480, 300)
	far := testEnemy(t, w, 2, "beast", 10, 480, 120)

	ri := -1
	for i, s := range p.Skills {
		if s.Kind == cards.SkillRanged {
			ri = i
			break
		}
	}
	if ri < 0 {
		t.Fatal("ruby has no ranged skill")
	}
	p.Skills[ri].Shape = cards.ShapeShot
	w.Input("p", Input{T: "sk", I: ri, FX: 0, FY: -1})
	if len(w.projs) != 1 {
		t.Fatalf("%d projectiles in flight, want 1", len(w.projs))
	}
	for i := 0; i < 20 && len(w.projs) > 0; i++ {
		w.stepCombat(tick)
	}
	if len(w.projs) != 0 {
		t.Fatal("the projectile never landed")
	}
	if near.HP >= near.MaxHP {
		t.Error("the nearer enemy took no damage")
	}
	if far.HP != far.MaxHP {
		t.Errorf("the farther enemy was hurt too: %v/%v", far.HP, far.MaxHP)
	}
}

func TestTelegraphUsesItsEnemysDamage(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]
	p.Pos = vec{480, 320}
	p.Aura = 0 // so the telegraph's damage reaches health, where the two amounts differ
	weak := testEnemy(t, w, 1, "beast", 10, 200, 200)
	strong := testEnemy(t, w, 2, "beast", 40, 700, 200)

	// A circle telegraph raised by the strong enemy, landing on the player.
	w.tele(strong, &telegraph{Kind: "circle", X: 480, Y: 320, R: 40, Total: 0.1, mult: 1.0})
	for i := 0; i < 10; i++ {
		w.stepCombat(tick)
	}

	raw := strong.damage * 1.0
	dmg := raw * 100 / (100 + p.armor)
	wantHP := p.MaxHP - dmg
	if weak.HP != weak.MaxHP {
		t.Error("the weak enemy was hurt by the telegraph")
	}
	if math.Abs(p.HP-wantHP) > 1e-9 {
		t.Errorf("player hp %v, want %v (the strong enemy's %.0f-based damage, not the weak one's)", p.HP, wantHP, strong.damage)
	}
	weakDmg := weak.damage * 100 / (100 + p.armor)
	if math.Abs(p.HP-(p.MaxHP-weakDmg)) < 1e-9 {
		t.Errorf("the telegraph dealt the weak enemy's damage: hp %v", p.HP)
	}
}

func TestHostileProjectileHurtsPlayer(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]
	p.Pos = vec{480, 400}

	w.projs = append(w.projs, &projectile{ID: w.id(), Owner: -1, Pos: vec{480, 300}, Vel: vec{0, 520}, Life: 2, Dmg: 50, Hostile: true})
	for i := 0; i < 10 && len(w.projs) > 0; i++ {
		w.stepCombat(tick)
	}
	if p.HP >= p.MaxHP && p.Aura >= p.MaxAura {
		t.Error("the hostile projectile dealt no damage")
	}
	if len(w.projs) != 0 {
		t.Errorf("%d projectiles left after the hit, want 0", len(w.projs))
	}
}

func TestPlayerDownCallsRules(t *testing.T) {
	w, r := newTestWorld(t)
	w.Join(fighter("p", "ruby"))
	p := w.players["p"]

	w.hurtPlayer(p, 1e9)
	if p.HP != 0 {
		t.Errorf("hp %v after lethal damage, want 0", p.HP)
	}
	if r.downs != 1 || r.lastDown != p {
		t.Fatalf("playerDown called %d times, want exactly 1", r.downs)
	}
	// A downed player takes no further damage and no further callbacks.
	w.hurtPlayer(p, 1e9)
	if r.downs != 1 {
		t.Errorf("playerDown called %d times, want still 1", r.downs)
	}
}
