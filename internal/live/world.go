package live

import (
	"math"
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Fighter is who stands in a fight: a player with their real card (its
// level, IV, rarity and buffs set their stats), or the boss. Dealt is the
// damage a player already dealt per the database, shown when they rejoin a
// fight rebuilt after a restart.
type Fighter struct {
	PlayerID string
	Name     string
	Card     *cards.Card
	Level    int64
	IV       float64
	Rarity   int
	Buffs    int
	Dealt    float64
}

type skill struct {
	Name     string           `json:"name"`
	Kind     cards.SkillKind  `json:"kind"`
	Shape    cards.SkillShape `json:"shape,omitempty"`
	Power    int              `json:"power"`
	Cooldown float64          `json:"cd"`
	stun     float64
}

// skillsFor turns a card's attacks into real-time skills, the shortest
// cooldowns first so the first slot is a dependable basic attack.
func skillsFor(def *cards.Card) []skill {
	var out []skill
	for i := range def.Attacks {
		a := &def.Attacks[i]
		cd := 0.7 + float64(a.Cooldown)*1.3
		out = append(out, skill{Name: a.Name, Kind: cards.AttackKind(a), Shape: cards.AttackShape(a), stun: float64(a.Stun), Power: a.Power, Cooldown: cd})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Cooldown < out[j].Cooldown })
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

type player struct {
	ID       int    // short wire id, echoed in snapshots
	PlayerID string // the real player's id; the Join/Leave/Input key
	Name     string
	Card     string
	Body     string
	Palette  []string

	Pos  vec
	Face vec
	Move vec

	HP, MaxHP, Aura, MaxAura float64
	damage, armor, healing   float64
	speed                    float64

	Skills    []skill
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

	// ackAge is how long the last move input has been in force, so the
	// client knows which of its own moments a snapshot shows. ahead is how
	// much of the coming step an input already played out.
	ackAge float64
	ahead  float64
	// sweeps are the stretches rolled or dashed through since the last step.
	sweeps []sweep
}

// sweep is one stretch of a roll or a dash.
type sweep struct{ from, to vec }

type motion struct {
	dir    vec
	t      float64
	total  float64
	dist   float64
	invuln bool
	hit    bool
	dmg    float64
	stun   float64
	air    bool         // a leap: pits do not stop it
	hits   map[int]bool // a boss charge's players, or a dash's enemies, hit so far
}

type projectile struct {
	ID      int
	Owner   int
	Pos     vec
	Vel     vec
	Life    float64
	Dmg     float64
	R       float64      // its size, 0 for a plain shot
	Stun    float64      // the stagger a player's shot deals
	hits    map[int]bool // set for a piercing shot: the enemies already hit
	Hostile bool         // fired at the players, not by them
}

type event struct {
	K  string  `json:"k"` // hit (enemy hurt), hurt (player hurt), heal, down, sem, slash, roll, boom, stagger, rage
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	N  int     `json:"n,omitempty"`
	ID int     `json:"id,omitempty"`
	DX float64 `json:"dx,omitempty"`
	DY float64 `json:"dy,omitempty"`
	S  string  `json:"s,omitempty"` // a slash's shape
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
	drain float64 // of max aura, torn off whoever it hits
	src   *enemy  // whose attack this is; its damage is what lands
	after func()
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
		// Whoever stands on the tip is inside, whatever the angle says.
		return d.len() <= r || (d.len() <= t.R+r && vec{t.DX, t.DY}.angleTo(d) <= t.Arc/2)
	case "line":
		dir := vec{t.DX, t.DY}
		along := d.dot(dir)
		across := math.Abs(d.X*dir.Y - d.Y*dir.X)
		return along >= -r && along <= t.R+r && across <= t.W/2+r
	}
	return false
}

// rules are the parts of a fight the mode decides: when damage and inputs
// land, what a hit and a knockout mean, and where players appear. The
// arena's Fight and the dungeon's Run both implement it.
type rules interface {
	fighting() bool                            // inputs and damage land only while true
	beforeHit(p *player, e *enemy)             // arena: pool growth
	afterHit(p *player, e *enemy, dmg float64) // arena: dealtSince, charge; dungeon: kills/drops
	playerDown(p *player)                      // arena: nothing; dungeon: run lost
	spawnPoint(p *player) vec                  // where (re)spawns put the player
}

// World is the shared combat core of both modes: the players, the enemies,
// the telegraphs, projectiles and events, stepped over one floor's solid
// geometry. Pure, no I/O; the mode wraps it (the arena's Fight, the
// dungeon's Run) and the hub steps it at 20 Hz.
type World struct {
	rng    *rand.Rand
	solids Solids
	rules  rules

	players map[string]*player // active, keyed by PlayerID
	gone    map[string]*player // left; their state is kept for a rejoin
	byID    map[int]*player    // active, keyed by wire id

	enemies []*enemy
	teles   []*telegraph
	projs   []*projectile
	events  []event

	// What only a dungeon does: a Grimm calling another, and one dying by
	// its own hand. Nil in the arena.
	summon func(by *enemy, at vec)
	perish func(e *enemy)

	// sent counts the events already carried by the snapshots of the
	// previous step; those raised by inputs since then are kept.
	sent   int
	nextID int
	ticks  int64
}

func newWorld(seed int64, s Solids, r rules) *World {
	return &World{
		rng:     rand.New(rand.NewSource(seed)),
		solids:  s,
		rules:   r,
		players: map[string]*player{},
		gone:    map[string]*player{},
		byID:    map[int]*player{},
	}
}

func (w *World) id() int { w.nextID++; return w.nextID }

// playersSorted lists the active fighters in wire id order, so anything
// iterating them (respawns, event order) is deterministic.
func (w *World) playersSorted() []*player {
	out := make([]*player, 0, len(w.players))
	for _, p := range w.players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *World) alivePlayers() []*player {
	var out []*player
	for _, p := range w.players {
		if p.down <= 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// liveEnemies lists the enemies still standing, in wire id order. Only a
// mode marks an enemy dead: the arena's boss stays standing at 0 health
// until the database decides the win, so the last hits still count.
func (w *World) liveEnemies() []*enemy {
	var out []*enemy
	for _, e := range w.enemies {
		if !e.dead {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// reachable lists the standing enemies a player can touch: a burrowed one is
// out of reach.
func (w *World) reachable() []*enemy {
	out := w.liveEnemies()
	keep := out[:0]
	for _, e := range out {
		if !e.under {
			keep = append(keep, e)
		}
	}
	return keep
}

// Join puts a fighter in the fight, keyed by PlayerID. A player who left
// rejoins with their health, cooldowns and damage kept; so does a second
// connection from the same player (the hub closes the old socket).
func (w *World) Join(p Fighter) (id int, rejoined bool) {
	if old := w.players[p.PlayerID]; old != nil {
		return old.ID, true
	}
	if old := w.gone[p.PlayerID]; old != nil {
		delete(w.gone, p.PlayerID)
		w.players[p.PlayerID] = old
		w.byID[old.ID] = old
		return old.ID, true
	}
	def := p.Card
	if def == nil {
		def = &cards.Card{ID: "unknown", Name: p.Name}
	}
	st := cards.ComputeStats(def, p.Level, p.IV, p.Rarity, p.Buffs)
	pl := &player{
		ID: w.id(), PlayerID: p.PlayerID, Name: p.Name, Card: def.ID,
		Body: cards.BodyOf(def), Palette: cards.PaletteOf(def),
		MaxHP: float64(st.Health), MaxAura: float64(st.Aura),
		damage: float64(st.Damage), armor: float64(st.Armor), healing: float64(st.Healing),
		speed:  baseMoveSpeed + speedPerStat*float64(st.Speed),
		Skills: skillsFor(def), Face: vec{0, -1}, anim: "idle",
		dealt: p.Dealt,
	}
	if def.Semblance != nil {
		pl.semHeal, pl.semPower = def.Semblance.Heal, def.Semblance.Power
	}
	if pl.semPower == 0 {
		pl.semPower = 110
	}
	pl.cds = make([]float64, len(pl.Skills))
	w.respawn(pl, 1)
	w.players[p.PlayerID] = pl
	w.byID[pl.ID] = pl
	return pl.ID, false
}

// Leave removes a player's body from the fight; their damage dealt stays
// counted, and Join brings them back with their state.
func (w *World) Leave(playerID string) {
	p := w.players[playerID]
	if p == nil {
		return
	}
	delete(w.players, playerID)
	delete(w.byID, p.ID)
	w.gone[playerID] = p
}

// Players counts the active players.
func (w *World) Players() int { return len(w.players) }

func (w *World) respawn(p *player, hpFrac float64) {
	p.HP, p.Aura = p.MaxHP*hpFrac, p.MaxAura
	p.down, p.motion = 0, nil
	p.Pos = w.rules.spawnPoint(p)
	p.Face = vec{0, -1}
}

// --- input ---------------------------------------------------------------

// Input is one client input.
type Input struct {
	// At is how long after the last step the input arrived, in seconds. The
	// hub stamps it; a client cannot.
	At float64 `json:"-"`

	T   string  `json:"t"` // mv, sk, roll, sem
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	FX  float64 `json:"fx"`
	FY  float64 `json:"fy"`
	I   int     `json:"i"`
	Seq int     `json:"sq"`
}

// dir reads a direction, normalised to length ≤ 1; ok is false when a
// component is not a plain number.
func dir(x, y float64) (v vec, ok bool) {
	v = vec{x, y}
	if !v.finite() {
		return vec{}, false
	}
	if l := v.len(); l > 1 {
		return v.mul(1 / l), true
	}
	return v, true
}

// Input applies one client input. Hostile ones are refused: a non-finite
// input is dropped whole, out-of-range directions are normalised to length
// ≤ 1, and bad skill indexes are ignored. Movement speed is bounded by the
// tick itself, however many inputs arrive.
func (w *World) Input(playerID string, in Input) {
	if !w.rules.fighting() {
		return
	}
	p := w.players[playerID]
	if p == nil {
		return
	}
	w.catchUp(p, in.At)
	switch in.T {
	case "mv":
		move, ok := dir(in.X, in.Y)
		if !ok {
			return
		}
		if p.down > 0 {
			return
		}
		p.Move = move
		if face, ok := dir(in.FX, in.FY); ok && face.len() > 0.01 {
			p.Face = face.norm()
		}
		p.lastInput, p.ackAge = in.Seq, -in.At
	case "sk":
		aim, ok := dir(in.FX, in.FY)
		if !ok {
			return
		}
		w.inputSkill(p, in.I, aim)
	case "roll":
		w.inputRoll(p)
	case "sem":
		w.inputSemblance(p)
	}
}

// catchUp plays the player on to the moment an input arrived, so what they did
// until then is over and the input starts where the client started it. The next
// step plays only the rest.
func (w *World) catchUp(p *player, at float64) {
	if at <= p.ahead {
		return
	}
	w.stepPlayer(p, at-p.ahead)
	p.ahead = at
}

func (w *World) inputSkill(p *player, i int, aim vec) {
	if p.down > 0 || p.motion != nil || i < 0 || i >= len(p.Skills) || p.cds[i] > cooldownGrace {
		return
	}
	if aim.len() > 0.01 {
		p.Face = aim.norm()
	}
	s := p.Skills[i]
	p.cds[i] += s.Cooldown
	dmg := float64(s.Power) * p.damage / 50
	p.anim, p.animT = "attack", 0.2
	switch s.Kind {
	case cards.SkillMelee:
		f := meleeForms[s.Shape]
		w.events = append(w.events, event{K: "slash", X: p.Pos.X, Y: p.Pos.Y, DX: p.Face.X, DY: p.Face.Y, ID: p.ID, S: string(s.Shape)})
		for _, e := range w.reachable() {
			to := e.Pos.sub(p.Pos)
			d := to.len()
			if d-e.R <= f.reach+playerRadius && p.Face.angleTo(to) <= f.arc/2+math.Atan2(e.R, d) {
				w.hitEnemy(p, e, dmg*f.mult)
				w.stagger(e, s.stun*f.stun, to.norm().mul(f.push))
			}
		}
	case cards.SkillRanged:
		shot := func(d vec, mult float64) *projectile {
			pr := &projectile{ID: w.id(), Owner: p.ID, Pos: p.Pos.add(d.mul(playerRadius + 4)), Vel: d.mul(projSpeed), Life: projLife, Dmg: dmg * mult, Stun: s.stun * mult}
			w.projs = append(w.projs, pr)
			return pr
		}
		switch s.Shape {
		case cards.ShapeSpread:
			for i := -1; i <= 1; i++ {
				shot(p.Face.rotate(float64(i)*spreadAngle), spreadMult)
			}
		case cards.ShapePierce:
			shot(p.Face, pierceMult).hits = map[int]bool{}
		default:
			shot(p.Face, 0.75)
		}
	case cards.SkillDash:
		p.motion = &motion{dir: p.Face, total: dashTime, dist: dashDistance, invuln: true, dmg: dmg * 1.2, stun: s.stun, hits: map[int]bool{}}
		w.events = append(w.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	}
}

func (w *World) inputRoll(p *player) {
	if p.down > 0 || p.motion != nil || p.rollCD > cooldownGrace {
		return
	}
	d := p.Move
	if d.len() < 0.1 {
		d = p.Face
	}
	p.rollCD += rollCooldown
	p.motion = &motion{dir: d.norm(), total: rollTime, dist: rollDistance, invuln: true, hit: true}
	w.events = append(w.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
}

func (w *World) inputSemblance(p *player) {
	if p.down > 0 || p.charge < semblanceFull {
		return
	}
	p.charge = 0
	p.anim, p.animT = "attack", 0.35
	w.events = append(w.events, event{K: "sem", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	for _, e := range w.reachable() {
		if e.Pos.dist(p.Pos)-e.R <= semblanceR {
			w.hitEnemy(p, e, float64(p.semPower)*p.damage/50*2.5)
			w.stagger(e, semblanceStun, vec{})
		}
	}
	// Healing semblances heal everyone around; the others still patch up a little.
	heal := 0.12
	if p.semHeal > 0 {
		heal = 0.25 + float64(p.semHeal)/400
	}
	for _, o := range w.playersSorted() {
		if o.down == 0 && o.Pos.dist(p.Pos) <= semblanceR*1.5 {
			amt := o.MaxHP * heal
			o.HP = math.Min(o.MaxHP, o.HP+amt)
			w.events = append(w.events, event{K: "heal", X: o.Pos.X, Y: o.Pos.Y - 20, N: int(amt), ID: o.ID})
		}
	}
}

// --- simulation ----------------------------------------------------------

// beginStep opens a step: the events the last snapshots carried go, those
// inputs raised since stay, and the clocks advance whatever the phase. Call
// endStep once the step is over.
func (w *World) beginStep(dt float64) {
	w.events = append(w.events[:0], w.events[w.sent:]...)
	w.ticks++
	for _, p := range w.players {
		p.ackAge += dt
	}
}

func (w *World) endStep() {
	w.sent = len(w.events)
	for _, p := range w.players {
		p.sweeps = p.sweeps[:0]
	}
}

// stepCombat advances the combat by dt: the players, the projectiles, the
// enemies, then the telegraphs, in that order.
func (w *World) stepCombat(dt float64) {
	for _, p := range w.playersSorted() {
		w.stepPlayer(p, dt-p.ahead)
		p.ahead = 0
	}
	w.stepProjectiles(dt)
	for _, e := range w.liveEnemies() {
		w.stepEnemy(e, dt)
	}
	w.stepTelegraphs(dt)
}

func (w *World) stepPlayer(p *player, dt float64) {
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
			w.respawn(p, 0.6)
		}
		return
	}
	p.sinceHit += dt
	if p.sinceHit > auraRegenDelay {
		p.Aura = math.Min(p.MaxAura, p.Aura+p.MaxAura*auraRegenRate*dt)
	}
	// A roll that ends partway leaves the rest of the step to walk.
	for m := p.motion; m != nil && dt > 1e-9; m = p.motion {
		slice := math.Min(dt, m.total-m.t)
		from := p.Pos
		p.Pos = w.collide(p.Pos.add(m.dir.mul(m.dist/m.total*slice)), playerRadius)
		p.sweeps = append(p.sweeps, sweep{from, p.Pos})
		if !m.hit {
			// A dash hurts every enemy it sweeps through, each once.
			for _, e := range w.reachable() {
				if m.hits[e.ID] {
					continue
				}
				if p.Pos.dist(e.Pos) <= e.R+playerRadius+8 {
					m.hits[e.ID] = true
					w.hitEnemy(p, e, m.dmg)
					w.stagger(e, m.stun, vec{})
				}
			}
		}
		m.t += slice
		dt -= slice
		if m.t >= m.total-1e-9 {
			p.motion = nil
		}
	}
	if dt > 1e-9 && p.Move.len() > 0 {
		p.Pos = w.collide(p.Pos.add(p.Move.mul(p.speed*dt)), playerRadius)
		if p.anim == "idle" {
			p.anim = "walk"
		}
	}
}

func (w *World) stepProjectiles(dt float64) {
	keep := w.projs[:0]
	for _, pr := range w.projs {
		pr.Pos = pr.Pos.add(pr.Vel.mul(dt))
		pr.Life -= dt
		var hit bool
		if pr.Hostile {
			for _, p := range w.playersSorted() {
				if p.down > 0 {
					continue
				}
				if pr.Pos.dist(p.Pos) <= playerRadius+math.Max(6, pr.R) {
					w.hurtPlayer(p, pr.Dmg)
					hit = true
					break
				}
			}
		} else {
			// A player projectile hits the first enemy it touches; a
			// piercing one goes on, hitting each enemy once.
			for _, e := range w.reachable() {
				if !pr.hits[e.ID] && pr.Pos.dist(e.Pos) <= e.R+6 {
					if p := w.byID[pr.Owner]; p != nil {
						w.hitEnemy(p, e, pr.Dmg)
						w.stagger(e, pr.Stun, vec{})
					}
					if pr.hits != nil {
						pr.hits[e.ID] = true
						continue
					}
					hit = true
					break
				}
			}
		}
		blocked := hit || w.solids.Blocks(pr.Pos)
		if !blocked && pr.Life > 0 {
			keep = append(keep, pr)
		}
	}
	w.projs = keep
}

func (w *World) stepTelegraphs(dt float64) {
	keep := w.teles[:0]
	var landed []*telegraph
	for _, t := range w.teles {
		t.T -= dt
		if t.T > 0 {
			keep = append(keep, t)
			continue
		}
		landed = append(landed, t)
	}
	w.teles = keep
	for _, t := range landed {
		if t.mult > 0 {
			for _, p := range w.playersSorted() {
				if inside(t, p.Pos, playerRadius) {
					if t.drain > 0 && !p.untouchable() {
						p.Aura = math.Max(0, p.Aura-t.drain*p.MaxAura)
					}
					w.hurtPlayer(p, t.src.damage*t.mult)
				}
			}
		}
		w.events = append(w.events, event{K: "boom", X: t.X, Y: t.Y, ID: t.ID})
		// What follows may arm the next telegraph of the same attack.
		if t.after != nil && w.rules.fighting() {
			t.after()
		}
	}
	// An enemy whose last telegraph landed is free to act again, whatever
	// the others are winding up.
	for _, e := range w.enemies {
		if e.state != "wind" || w.winding(e) {
			continue
		}
		e.state = "idle"
		e.timer = 0.7 + w.rng.Float64()*0.9
		if w.enraged(e) {
			e.timer *= 0.6
		}
	}
}

// winding reports whether an enemy still has a telegraph on the floor.
func (w *World) winding(e *enemy) bool {
	for _, t := range w.teles {
		if t.src == e {
			return true
		}
	}
	return false
}

// dropTeles takes an enemy's telegraphs back; shots already flying go on.
func (w *World) dropTeles(e *enemy) {
	keep := make([]*telegraph, 0, len(w.teles))
	for _, t := range w.teles {
		if t.src != e {
			keep = append(keep, t)
		}
	}
	w.teles = keep
}

// stagger adds a hit's stun to an enemy's poise. Past its limit the enemy
// reels: its attack is called off and it stands still for a moment, then
// holds steady for a while so nobody is locked down. push moves it. Bosses
// shrug all of it off.
func (w *World) stagger(e *enemy, stun float64, push vec) {
	if e.dead || e.Behavior == "boss" || e.HP <= 0 {
		return
	}
	if push.len() > 0 && e.charge == nil {
		e.Pos = w.solids.Collide(e.Pos.add(push), e.R, e.Flying)
	}
	if e.steady > 0 || e.reel > 0 {
		return
	}
	e.poise += stun
	limit := poiseLimit
	if e.Body == "giant" {
		limit *= giantPoise
	}
	if e.Elite {
		limit *= elitePoise
	}
	if e.poise < limit {
		return
	}
	e.poise, e.reel, e.steady = 0, reelTime, reelTime+steadyTime
	e.charge, e.state, e.timer = nil, "idle", 0.3
	w.dropTeles(e)
	w.events = append(w.events, event{K: "stagger", X: e.Pos.X, Y: e.Pos.Y - e.R, ID: e.ID})
}

// tele arms one enemy's telegraph: a wire id, the enemy as its damage
// source, and the enraged speed-up.
func (w *World) tele(e *enemy, t *telegraph) {
	t.ID = w.id()
	t.src = e
	if w.enraged(e) {
		t.Total *= 0.8
	}
	t.T = t.Total
	w.teles = append(w.teles, t)
	e.state = "wind"
}

// enraged reports whether an enemy is low enough to speed up.
func (w *World) enraged(e *enemy) bool { return e.HP < e.MaxHP*0.3 }

// hitEnemy lands one raw hit on an enemy: its armour and a little
// variance turn it into damage, then the mode's hooks see it.
func (w *World) hitEnemy(p *player, e *enemy, raw float64) {
	dmg := raw * 100 / (100 + e.armor) * (0.9 + w.rng.Float64()*0.2)
	if !w.rules.fighting() || dmg <= 0 {
		return
	}
	w.rules.beforeHit(p, e)
	e.HP = math.Max(0, e.HP-dmg)
	e.flash = 0.08
	p.dealt += dmg
	w.rules.afterHit(p, e, dmg)
	w.events = append(w.events, event{K: "hit", X: e.Pos.X + w.rng.Float64()*30 - 15, Y: e.Pos.Y - e.R, N: int(dmg), ID: p.ID})
}

// untouchable reports whether nothing can hurt the player right now: down,
// or in the middle of a roll or a dash.
func (p *player) untouchable() bool {
	return p.down > 0 || (p.motion != nil && p.motion.invuln)
}

func (w *World) hurtPlayer(p *player, raw float64) {
	if p.untouchable() {
		return
	}
	dmg := raw * 100 / (100 + p.armor)
	p.sinceHit = 0
	absorbed := math.Min(p.Aura, dmg)
	p.Aura -= absorbed
	p.HP -= dmg - absorbed
	w.events = append(w.events, event{K: "hurt", X: p.Pos.X, Y: p.Pos.Y - 20, N: int(dmg), ID: p.ID})
	if p.HP <= 0 {
		p.HP, p.down, p.motion = 0, knockoutTime, nil
		w.events = append(w.events, event{K: "down", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
		w.rules.playerDown(p)
	}
}

// collide pushes a player circle out of the floor's solids and out of
// every enemy still standing.
func (w *World) collide(p vec, r float64) vec {
	p = w.solids.Collide(p, r, false)
	for _, e := range w.reachable() {
		p = pushOut(p, r, circle{e.Pos, e.R})
	}
	// An enemy may push the player back into a wall: collide once more.
	return w.solids.Collide(p, r, false)
}

func (w *World) roster() []rosterEntry {
	var out []rosterEntry
	for _, p := range w.playersSorted() {
		out = append(out, rosterEntry{ID: p.ID, Name: p.Name, Card: p.Card, Body: p.Body, Palette: p.Palette, Skills: p.Skills})
	}
	return out
}
