package main

import (
	"math"
	"math/rand"
	"sort"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Tuning knobs. Everything about how the arena feels lives here.
const (
	tickRate = 20
	worldW   = 960.0
	worldH   = 640.0
	wall     = 24.0

	cardLevel  = 20
	cardIV     = 70.0
	cardRarity = 2

	playerRadius   = 12.0
	baseMoveSpeed  = 150.0 // px/s, plus speedPerStat × the card's speed stat
	speedPerStat   = 1.5
	rollDistance   = 130.0
	rollTime       = 0.22
	rollCooldown   = 2.5
	meleeRange     = 58.0
	meleeArc       = 110.0 * math.Pi / 180
	projSpeed      = 520.0
	projLife       = 0.9
	dashDistance   = 150.0
	dashTime       = 0.18
	knockoutTime   = 6.0
	auraRegenDelay = 3.0
	auraRegenRate  = 0.10 // of max aura per second
	semblanceFull  = 100.0
	chargePerDmg   = 100.0 / 1400
	semblanceR     = 120.0

	bossBaseHP      = 9000.0
	bossHPPerPlayer = 5000.0
	bossMoveSpeed   = 70.0
	fightTime       = 240.0
	endScreenTime   = 8.0
)

type vec struct{ X, Y float64 }

func (a vec) add(b vec) vec      { return vec{a.X + b.X, a.Y + b.Y} }
func (a vec) sub(b vec) vec      { return vec{a.X - b.X, a.Y - b.Y} }
func (a vec) mul(k float64) vec  { return vec{a.X * k, a.Y * k} }
func (a vec) dot(b vec) float64  { return a.X*b.X + a.Y*b.Y }
func (a vec) len() float64       { return math.Hypot(a.X, a.Y) }
func (a vec) dist(b vec) float64 { return a.sub(b).len() }
func (a vec) angleTo(b vec) float64 {
	return math.Abs(math.Remainder(math.Atan2(b.Y, b.X)-math.Atan2(a.Y, a.X), 2*math.Pi))
}
func (a vec) norm() vec {
	l := a.len()
	if l < 1e-9 {
		return vec{}
	}
	return vec{a.X / l, a.Y / l}
}

type circle struct {
	Pos vec     `json:"p"`
	R   float64 `json:"r"`
}

var pillars = []circle{
	{vec{250, 190}, 26}, {vec{710, 190}, 26}, {vec{250, 450}, 26}, {vec{710, 450}, 26},
}

type skillKind string

const (
	kindMelee  skillKind = "melee"
	kindRanged skillKind = "ranged"
	kindDash   skillKind = "dash"
)

type skill struct {
	Name     string    `json:"name"`
	Kind     skillKind `json:"kind"`
	Power    int       `json:"power"`
	Cooldown float64   `json:"cd"`
}

var (
	dashWords   = []string{"rush", "lunge", "leap", "dash", "charge", "dive", "pounce", "tackle", "blitz", "sprint"}
	rangedWords = []string{"shot", "shoot", "fire", "snipe", "bullet", "arrow", "blast", "bolt", "gun", "beam", "missile", "laser", "throw", "volley", "cannon", "flare", "ice", "glyph", "spear", "rocket"}
)

func classify(name string) skillKind {
	n := strings.ToLower(name)
	for _, w := range dashWords {
		if strings.Contains(n, w) {
			return kindDash
		}
	}
	for _, w := range rangedWords {
		if strings.Contains(n, w) {
			return kindRanged
		}
	}
	return kindMelee
}

// skillsFor turns a card's attacks into real-time skills, the strongest
// melee or ranged one first so left click is a dependable basic attack.
func skillsFor(def *cards.Card) []skill {
	var out []skill
	for _, a := range def.Attacks {
		cd := 0.7 + float64(a.Cooldown)*1.3
		out = append(out, skill{Name: a.Name, Kind: classify(a.Name), Power: a.Power, Cooldown: cd})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Cooldown < out[j].Cooldown })
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

type player struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Card    string   `json:"card"`
	Body    string   `json:"body"`
	Palette []string `json:"pal"`

	Pos  vec `json:"-"`
	Face vec `json:"-"`
	Move vec `json:"-"`

	HP, MaxHP, Aura, MaxAura float64 `json:"-"`
	damage, armor, healing   float64
	speed                    float64

	Skills    []skill   `json:"skills"`
	cds       []float64 // remaining cooldown per skill
	rollCD    float64
	charge    float64
	down      float64
	sinceHit  float64
	dealt     float64
	anim      string
	animT     float64
	motion    *motion // roll or dash in progress
	semHeal   int
	semPower  int
	lastInput int
}

type motion struct {
	dir    vec
	t      float64
	total  float64
	dist   float64
	invuln bool
	hit    bool
	dmg    float64
	hits   map[int]bool // players a boss charge already hit
}

type boss struct {
	Card, Name, Body string
	Palette          []string
	Pos, Face        vec
	R                float64
	HP, MaxHP        float64
	damage, armor    float64
	state            string // idle, wind, charge
	timer            float64
	target           int
	charge           *motion
	flash            float64
	rot              int
}

type telegraph struct {
	ID    int     `json:"id"`
	Kind  string  `json:"k"` // circle, ring, cone, line
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	DX    float64 `json:"dx"`
	DY    float64 `json:"dy"`
	R     float64 `json:"r"`
	R2    float64 `json:"r2,omitempty"`
	Arc   float64 `json:"arc,omitempty"`
	W     float64 `json:"w,omitempty"`
	T     float64 `json:"t"`
	Total float64 `json:"tt"`
	mult  float64
	after func()
}

type projectile struct {
	ID    int
	Owner int
	Pos   vec
	Vel   vec
	Life  float64
	Dmg   float64
}

type event struct {
	K  string  `json:"k"` // hit (boss hurt), hurt (player hurt), heal, down, sem, slash, roll
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	N  int     `json:"n,omitempty"`
	ID int     `json:"id,omitempty"`
	DX float64 `json:"dx,omitempty"`
	DY float64 `json:"dy,omitempty"`
}

type game struct {
	rng      *rand.Rand
	players  map[int]*player
	boss     *boss
	bossCard string
	teles    []*telegraph
	projs    []*projectile
	events   []event
	nextID   int
	phase    string // fight, won, lost
	phaseT   float64
	timeLeft float64
}

func newGame(bossCard string) *game {
	g := &game{rng: rand.New(rand.NewSource(rand.Int63())), players: map[int]*player{}, bossCard: bossCard}
	g.reset()
	return g
}

func (g *game) id() int { g.nextID++; return g.nextID }

func (g *game) reset() {
	def := cards.Cards[g.bossCard]
	st := cards.ComputeStats(def, cardLevel, cardIV, cardRarity, 0)
	b := &boss{
		Card: def.ID, Name: def.Name, Body: grimmBody(def.ID), Palette: paletteFor(def.ID),
		Pos: vec{worldW / 2, worldH/2 - 40}, Face: vec{0, 1},
		damage: float64(st.Damage), armor: float64(st.Armor),
		state: "idle", timer: 2,
	}
	b.R = map[string]float64{"beast": 30, "flyer": 30, "giant": 42}[b.Body]
	b.MaxHP = bossBaseHP + bossHPPerPlayer*math.Max(0, float64(len(g.players)-1))
	b.HP = b.MaxHP
	g.boss = b
	g.teles, g.projs = nil, nil
	g.phase, g.timeLeft = "fight", fightTime
	for _, p := range g.players {
		g.respawn(p, 1)
	}
}

func (g *game) addPlayer(name, cardID string) *player {
	def := cards.Cards[cardID]
	st := cards.ComputeStats(def, cardLevel, cardIV, cardRarity, 0)
	p := &player{
		ID: g.id(), Name: name, Card: def.ID, Body: charBody(def), Palette: paletteFor(def.ID),
		MaxHP: float64(st.Health), MaxAura: float64(st.Aura),
		damage: float64(st.Damage), armor: float64(st.Armor), healing: float64(st.Healing),
		speed:  baseMoveSpeed + speedPerStat*float64(st.Speed),
		Skills: skillsFor(def), Face: vec{0, -1}, anim: "idle",
	}
	if def.Semblance != nil {
		p.semHeal, p.semPower = def.Semblance.Heal, def.Semblance.Power
	}
	if p.semPower == 0 {
		p.semPower = 110
	}
	p.cds = make([]float64, len(p.Skills))
	g.respawn(p, 1)
	g.players[p.ID] = p
	// A newcomer makes the boss tougher, keeping its health fraction.
	if g.phase == "fight" && len(g.players) > 1 {
		frac := g.boss.HP / g.boss.MaxHP
		g.boss.MaxHP += bossHPPerPlayer
		g.boss.HP = g.boss.MaxHP * frac
	}
	return p
}

func (g *game) removePlayer(id int) {
	delete(g.players, id)
	if g.phase == "fight" && len(g.players) > 0 {
		frac := g.boss.HP / g.boss.MaxHP
		g.boss.MaxHP = math.Max(bossBaseHP, g.boss.MaxHP-bossHPPerPlayer)
		g.boss.HP = g.boss.MaxHP * frac
	}
}

func (g *game) respawn(p *player, hpFrac float64) {
	p.HP, p.Aura = p.MaxHP*hpFrac, p.MaxAura
	p.down, p.motion = 0, nil
	p.Pos = vec{worldW/2 + g.rng.Float64()*300 - 150, worldH - wall - 40}
	p.Face = vec{0, -1}
}

// --- input ---------------------------------------------------------------

func (g *game) inputMove(p *player, dir, face vec, seq int) {
	if l := dir.len(); l > 1 {
		dir = dir.mul(1 / l)
	}
	p.Move = dir
	if face.len() > 0.01 {
		p.Face = face.norm()
	}
	p.lastInput = seq
}

func (g *game) inputSkill(p *player, i int, aim vec) {
	if g.phase != "fight" || p.down > 0 || p.motion != nil || i < 0 || i >= len(p.Skills) || p.cds[i] > 0 {
		return
	}
	if aim.len() > 0.01 {
		p.Face = aim.norm()
	}
	s := p.Skills[i]
	p.cds[i] = s.Cooldown
	dmg := float64(s.Power) * p.damage / 50
	p.anim, p.animT = "attack", 0.2
	switch s.Kind {
	case kindMelee:
		g.events = append(g.events, event{K: "slash", X: p.Pos.X, Y: p.Pos.Y, DX: p.Face.X, DY: p.Face.Y, ID: p.ID})
		b := g.boss
		to := b.Pos.sub(p.Pos)
		d := to.len()
		if d-b.R <= meleeRange+playerRadius && p.Face.angleTo(to) <= meleeArc/2+math.Atan2(b.R, d) {
			g.hitBoss(p, dmg)
		}
	case kindRanged:
		g.projs = append(g.projs, &projectile{ID: g.id(), Owner: p.ID, Pos: p.Pos.add(p.Face.mul(playerRadius + 4)), Vel: p.Face.mul(projSpeed), Life: projLife, Dmg: dmg * 0.75})
	case kindDash:
		p.motion = &motion{dir: p.Face, total: dashTime, dist: dashDistance, invuln: true, dmg: dmg * 1.2}
		g.events = append(g.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	}
}

func (g *game) inputRoll(p *player) {
	if g.phase != "fight" || p.down > 0 || p.motion != nil || p.rollCD > 0 {
		return
	}
	dir := p.Move
	if dir.len() < 0.1 {
		dir = p.Face
	}
	p.rollCD = rollCooldown
	p.motion = &motion{dir: dir.norm(), total: rollTime, dist: rollDistance, invuln: true, hit: true}
	g.events = append(g.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
}

func (g *game) inputSemblance(p *player) {
	if g.phase != "fight" || p.down > 0 || p.charge < semblanceFull {
		return
	}
	p.charge = 0
	p.anim, p.animT = "attack", 0.35
	g.events = append(g.events, event{K: "sem", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	if g.boss.Pos.dist(p.Pos)-g.boss.R <= semblanceR {
		g.hitBoss(p, float64(p.semPower)*p.damage/50*2.5)
	}
	// Healing semblances heal everyone around; the others still patch up a little.
	heal := 0.12
	if p.semHeal > 0 {
		heal = 0.25 + float64(p.semHeal)/400
	}
	for _, o := range g.players {
		if o.down == 0 && o.Pos.dist(p.Pos) <= semblanceR*1.5 {
			amt := o.MaxHP * heal
			o.HP = math.Min(o.MaxHP, o.HP+amt)
			g.events = append(g.events, event{K: "heal", X: o.Pos.X, Y: o.Pos.Y - 20, N: int(amt), ID: o.ID})
		}
	}
}

// --- simulation ----------------------------------------------------------

func (g *game) hitBoss(p *player, raw float64) {
	b := g.boss
	dmg := raw * 100 / (100 + b.armor) * (0.9 + g.rng.Float64()*0.2)
	if g.phase != "fight" || dmg <= 0 {
		return
	}
	b.HP = math.Max(0, b.HP-dmg)
	b.flash = 0.08
	p.dealt += dmg
	p.charge = math.Min(semblanceFull, p.charge+dmg*chargePerDmg)
	g.events = append(g.events, event{K: "hit", X: b.Pos.X + g.rng.Float64()*30 - 15, Y: b.Pos.Y - b.R, N: int(dmg), ID: p.ID})
	if b.HP <= 0 {
		g.phase, g.phaseT = "won", endScreenTime
		g.teles = nil
	}
}

func (g *game) hurtPlayer(p *player, raw float64) {
	if p.down > 0 || (p.motion != nil && p.motion.invuln) {
		return
	}
	dmg := raw * 100 / (100 + p.armor)
	p.sinceHit = 0
	absorbed := math.Min(p.Aura, dmg)
	p.Aura -= absorbed
	p.HP -= dmg - absorbed
	g.events = append(g.events, event{K: "hurt", X: p.Pos.X, Y: p.Pos.Y - 20, N: int(dmg), ID: p.ID})
	if p.HP <= 0 {
		p.HP, p.down, p.motion = 0, knockoutTime, nil
		g.events = append(g.events, event{K: "down", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	}
}

func clampToWorld(p vec, r float64) vec {
	p.X = math.Max(wall+r, math.Min(worldW-wall-r, p.X))
	p.Y = math.Max(wall+r, math.Min(worldH-wall-r, p.Y))
	return p
}

func pushOut(p vec, r float64, c circle) vec {
	d := p.sub(c.Pos)
	if l := d.len(); l < r+c.R {
		if l < 1e-6 {
			d, l = vec{0, 1}, 1
		}
		return c.Pos.add(d.mul((r + c.R) / l))
	}
	return p
}

func (g *game) collide(p vec, r float64) vec {
	for _, c := range pillars {
		p = pushOut(p, r, c)
	}
	p = pushOut(p, r, circle{g.boss.Pos, g.boss.R})
	return clampToWorld(p, r)
}

func (g *game) step(dt float64) {
	if g.phase != "fight" {
		g.phaseT -= dt
		if g.phaseT <= 0 {
			g.reset()
		}
		return
	}
	g.timeLeft -= dt
	if g.timeLeft <= 0 {
		g.phase, g.phaseT, g.teles = "lost", endScreenTime, nil
		return
	}

	for _, p := range g.players {
		g.stepPlayer(p, dt)
	}
	g.stepProjectiles(dt)
	g.stepBoss(dt)
	g.stepTelegraphs(dt)
}

func (g *game) stepPlayer(p *player, dt float64) {
	for i := range p.cds {
		p.cds[i] = math.Max(0, p.cds[i]-dt)
	}
	p.rollCD = math.Max(0, p.rollCD-dt)
	p.animT -= dt
	if p.animT <= 0 {
		p.anim = "idle"
	}
	if p.down > 0 {
		p.down -= dt
		if p.down <= 0 {
			g.respawn(p, 0.6)
		}
		return
	}
	p.sinceHit += dt
	if p.sinceHit > auraRegenDelay {
		p.Aura = math.Min(p.MaxAura, p.Aura+p.MaxAura*auraRegenRate*dt)
	}

	if m := p.motion; m != nil {
		step := m.dist / m.total * dt
		p.Pos = g.collide(p.Pos.add(m.dir.mul(step)), playerRadius)
		if !m.hit && p.Pos.dist(g.boss.Pos) <= g.boss.R+playerRadius+8 {
			m.hit = true
			g.hitBoss(p, m.dmg)
		}
		m.t += dt
		if m.t >= m.total {
			p.motion = nil
		}
		return
	}
	if p.Move.len() > 0 {
		p.Pos = g.collide(p.Pos.add(p.Move.mul(p.speed*dt)), playerRadius)
		if p.anim == "idle" {
			p.anim = "walk"
		}
	}
}

func (g *game) stepProjectiles(dt float64) {
	keep := g.projs[:0]
	for _, pr := range g.projs {
		pr.Pos = pr.Pos.add(pr.Vel.mul(dt))
		pr.Life -= dt
		hit := pr.Pos.dist(g.boss.Pos) <= g.boss.R+6
		if hit {
			if p := g.players[pr.Owner]; p != nil {
				g.hitBoss(p, pr.Dmg)
			}
		}
		blocked := false
		for _, c := range pillars {
			if pr.Pos.dist(c.Pos) <= c.R {
				blocked = true
			}
		}
		out := pr.Pos.X < wall || pr.Pos.Y < wall || pr.Pos.X > worldW-wall || pr.Pos.Y > worldH-wall
		if !hit && !blocked && !out && pr.Life > 0 {
			keep = append(keep, pr)
		}
	}
	g.projs = keep
}

func (g *game) alivePlayers() []*player {
	var out []*player
	for _, p := range g.players {
		if p.down <= 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (g *game) stepBoss(dt float64) {
	b := g.boss
	b.flash = math.Max(0, b.flash-dt)
	alive := g.alivePlayers()

	if m := b.charge; m != nil {
		b.Pos = clampToWorld(b.Pos.add(m.dir.mul(m.dist/m.total*dt)), b.R)
		for _, p := range alive {
			if !m.hits[p.ID] && p.Pos.dist(b.Pos) <= b.R+playerRadius {
				m.hits[p.ID] = true
				g.hurtPlayer(p, b.damage*1.5)
			}
		}
		m.t += dt
		if m.t >= m.total {
			b.charge = nil
		}
		return
	}

	if len(alive) == 0 {
		return
	}
	target := g.players[b.target]
	if target == nil || target.down > 0 {
		target = alive[g.rng.Intn(len(alive))]
		b.target = target.ID
	}
	to := target.Pos.sub(b.Pos)
	if b.state == "idle" {
		b.Face = to.norm()
		if to.len() > b.R+90 {
			b.Pos = clampToWorld(b.Pos.add(b.Face.mul(bossMoveSpeed*dt)), b.R)
		}
	}
	b.timer -= dt
	if b.timer > 0 || b.state == "wind" {
		return
	}
	g.bossAttack(target, alive)
}

// enraged speeds the boss up once it is low.
func (g *game) enraged() bool { return g.boss.HP < g.boss.MaxHP*0.3 }

func (g *game) tele(t *telegraph) {
	t.ID = g.id()
	if g.enraged() {
		t.Total *= 0.8
	}
	t.T = t.Total
	g.teles = append(g.teles, t)
	g.boss.state = "wind"
}

func (g *game) bossAttack(target *player, alive []*player) {
	b := g.boss
	dir := target.Pos.sub(b.Pos).norm()
	if dir.len() == 0 {
		dir = vec{0, 1}
	}
	b.Face = dir
	patterns := map[string][]string{
		"beast": {"slam", "cone", "charge", "slam", "cone"},
		"flyer": {"rain", "charge", "rain", "ring"},
		"giant": {"ring", "donut", "cone", "slam", "charge"},
	}[b.Body]
	pat := patterns[b.rot%len(patterns)]
	b.rot += 1 + g.rng.Intn(2)

	switch pat {
	case "slam":
		g.tele(&telegraph{Kind: "circle", X: target.Pos.X, Y: target.Pos.Y, R: 75, Total: 1.1, mult: 1.6})
	case "cone":
		g.tele(&telegraph{Kind: "cone", X: b.Pos.X, Y: b.Pos.Y, DX: dir.X, DY: dir.Y, R: 230, Arc: 80 * math.Pi / 180, Total: 0.95, mult: 1.4})
	case "ring":
		g.tele(&telegraph{Kind: "circle", X: b.Pos.X, Y: b.Pos.Y, R: 170, Total: 1.5, mult: 1.8})
	case "donut":
		g.tele(&telegraph{Kind: "ring", X: b.Pos.X, Y: b.Pos.Y, R: 90, R2: 320, Total: 1.6, mult: 1.6})
	case "rain":
		n := 3
		if g.enraged() {
			n = 5
		}
		for i := 0; i < n; i++ {
			p := alive[g.rng.Intn(len(alive))].Pos
			off := vec{g.rng.Float64()*120 - 60, g.rng.Float64()*120 - 60}
			if i == 0 {
				off = vec{}
			}
			c := clampToWorld(p.add(off), 0)
			g.tele(&telegraph{Kind: "circle", X: c.X, Y: c.Y, R: 55, Total: 1.2 + float64(i)*0.15, mult: 1.2})
		}
	case "charge":
		length := math.Min(380, target.Pos.dist(b.Pos)+120)
		t := &telegraph{Kind: "line", X: b.Pos.X, Y: b.Pos.Y, DX: dir.X, DY: dir.Y, R: length, W: b.R * 2, Total: 1.0, mult: 0}
		t.after = func() { b.charge = &motion{dir: dir, total: 0.3, dist: length - b.R, hits: map[int]bool{}} }
		g.tele(t)
	}
}

func inside(t *telegraph, p vec, r float64) bool {
	o := vec{t.X, t.Y}
	d := p.sub(o)
	switch t.Kind {
	case "circle":
		return d.len() <= t.R+r
	case "ring":
		return d.len() >= t.R-r && d.len() <= t.R2+r
	case "cone":
		return d.len() <= t.R+r && vec{t.DX, t.DY}.angleTo(d) <= t.Arc/2
	case "line":
		dir := vec{t.DX, t.DY}
		along := d.dot(dir)
		across := math.Abs(d.X*dir.Y - d.Y*dir.X)
		return along >= -r && along <= t.R+r && across <= t.W/2+r
	}
	return false
}

func (g *game) stepTelegraphs(dt float64) {
	keep := g.teles[:0]
	for _, t := range g.teles {
		t.T -= dt
		if t.T > 0 {
			keep = append(keep, t)
			continue
		}
		if t.mult > 0 {
			for _, p := range g.players {
				if inside(t, p.Pos, playerRadius) {
					g.hurtPlayer(p, g.boss.damage*t.mult)
				}
			}
		}
		g.events = append(g.events, event{K: "boom", X: t.X, Y: t.Y, ID: t.ID})
		if t.after != nil {
			t.after()
		}
	}
	g.teles = keep
	if len(g.teles) == 0 && g.boss.state == "wind" {
		g.boss.state = "idle"
		g.boss.timer = 0.7 + g.rng.Float64()*0.9
		if g.enraged() {
			g.boss.timer *= 0.6
		}
	}
}

// --- snapshot --------------------------------------------------------------

type pSnap struct {
	ID     int       `json:"id"`
	X      float64   `json:"x"`
	Y      float64   `json:"y"`
	FX     float64   `json:"fx"`
	FY     float64   `json:"fy"`
	HP     int       `json:"hp"`
	MaxHP  int       `json:"mhp"`
	Aura   int       `json:"au"`
	MaxAu  int       `json:"mau"`
	Down   float64   `json:"dn,omitempty"`
	Anim   string    `json:"a"`
	Moving bool      `json:"mv,omitempty"`
	Roll   bool      `json:"rl,omitempty"`
	CDs    []float64 `json:"cd"`
	RollCD float64   `json:"rcd"`
	Charge float64   `json:"ch"`
	Dealt  int       `json:"dl"`
	Seq    int       `json:"sq"`
}

type bSnap struct {
	Card  string   `json:"card"`
	Name  string   `json:"name"`
	Body  string   `json:"body"`
	Pal   []string `json:"pal"`
	X     float64  `json:"x"`
	Y     float64  `json:"y"`
	FX    float64  `json:"fx"`
	FY    float64  `json:"fy"`
	R     float64  `json:"r"`
	HP    int      `json:"hp"`
	MaxHP int      `json:"mhp"`
	State string   `json:"st"`
	Flash bool     `json:"fl,omitempty"`
	Rage  bool     `json:"rage,omitempty"`
}

type snapshot struct {
	T      string       `json:"t"`
	Phase  string       `json:"ph"`
	Left   float64      `json:"tl"`
	Boss   bSnap        `json:"b"`
	Ps     []pSnap      `json:"p"`
	Teles  []*telegraph `json:"tg"`
	Projs  [][3]float64 `json:"pr"`
	Events []event      `json:"ev"`
}

func r1(f float64) float64 { return math.Round(f*10) / 10 }

func (g *game) snapshot() snapshot {
	b := g.boss
	s := snapshot{
		T: "s", Phase: g.phase, Left: r1(g.timeLeft),
		Boss: bSnap{Card: b.Card, Name: b.Name, Body: b.Body, Pal: b.Palette, X: r1(b.Pos.X), Y: r1(b.Pos.Y), FX: r1(b.Face.X), FY: r1(b.Face.Y),
			R: b.R, HP: int(math.Ceil(b.HP)), MaxHP: int(b.MaxHP), State: b.state, Flash: b.flash > 0, Rage: g.enraged()},
		Teles: g.teles, Events: g.events,
	}
	if b.charge != nil {
		s.Boss.State = "charge"
	}
	for _, p := range g.players {
		cds := make([]float64, len(p.cds))
		for i, c := range p.cds {
			cds[i] = r1(c)
		}
		s.Ps = append(s.Ps, pSnap{
			ID: p.ID, X: r1(p.Pos.X), Y: r1(p.Pos.Y), FX: r1(p.Face.X), FY: r1(p.Face.Y),
			HP: int(math.Ceil(p.HP)), MaxHP: int(p.MaxHP), Aura: int(p.Aura), MaxAu: int(p.MaxAura),
			Down: r1(p.down), Anim: p.anim, Moving: p.Move.len() > 0 && p.motion == nil, Roll: p.motion != nil,
			CDs: cds, RollCD: r1(p.rollCD), Charge: math.Floor(p.charge), Dealt: int(p.dealt), Seq: p.lastInput,
		})
	}
	sort.Slice(s.Ps, func(i, j int) bool { return s.Ps[i].ID < s.Ps[j].ID })
	for _, pr := range g.projs {
		s.Projs = append(s.Projs, [3]float64{r1(pr.Pos.X), r1(pr.Pos.Y), float64(pr.Owner)})
	}
	return s
}
