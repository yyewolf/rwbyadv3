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

// Options seed the fight's randomness; Practice marks a practice room,
// whose rounds roll a fresh Grimm each time. A non-nil Pool puts the fight
// in arena mode.
type Options struct {
	Seed     int64
	Practice bool
	Pool     *Pool
}

// Pool is the arena's persisted health pool, the live view of an arena row.
// The pool is the boss's health, the clock is the arena's EndsAt, growth
// only counts hitters the database has not seen yet, and a finished fight
// never resets.
type Pool struct {
	MaxHP    float64
	Dealt    float64
	Hitters  []string
	TimeLeft float64
}

type skill struct {
	Name     string          `json:"name"`
	Kind     cards.SkillKind `json:"kind"`
	Power    int             `json:"power"`
	Cooldown float64         `json:"cd"`
}

// skillsFor turns a card's attacks into real-time skills, the shortest
// cooldowns first so the first slot is a dependable basic attack.
func skillsFor(def *cards.Card) []skill {
	var out []skill
	for i := range def.Attacks {
		a := &def.Attacks[i]
		cd := 0.7 + float64(a.Cooldown)*1.3
		out = append(out, skill{Name: a.Name, Kind: cards.AttackKind(a), Power: a.Power, Cooldown: cd})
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

type projectile struct {
	ID    int
	Owner int
	Pos   vec
	Vel   vec
	Life  float64
	Dmg   float64
}

type event struct {
	K  string  `json:"k"` // hit (boss hurt), hurt (player hurt), heal, down, sem, slash, roll, boom
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	N  int     `json:"n,omitempty"`
	ID int     `json:"id,omitempty"`
	DX float64 `json:"dx,omitempty"`
	DY float64 `json:"dy,omitempty"`
}

// Fight is one room's live simulation: the players, the boss, its telegraphs,
// projectiles and the events raised since the last step. Pure, no I/O;
// the hub steps it at 20 Hz and sends snapshots to the clients.
type Fight struct {
	rng      *rand.Rand
	practice bool
	pool     *Pool // non-nil in arena mode

	bossFighter Fighter

	players map[string]*player // active, keyed by PlayerID
	gone    map[string]*player // left; their state is kept for a rejoin
	byID    map[int]*player    // active, keyed by wire id

	boss     *boss
	bossCard string
	teles    []*telegraph
	projs    []*projectile
	events   []event
	// sent counts the events already carried by the snapshots of the
	// previous step; those raised by inputs since then are kept.
	sent     int
	nextID   int
	phase    string // fight, won, lost
	phaseT   float64
	timeLeft float64
	ticks    int64
	rounds   int

	hitOnce    map[string]bool    // who has dealt damage this round
	growths    int                // pool growths taken (and not yet) by TakeGrowth
	dealtSince map[string]float64 // damage per player since the last DamageSince
	remainder  map[string]float64 // sub-unit damage left over by DamageSince
}

// NewFight starts a fight against the given boss: its card, level, IV,
// rarity and buffs set the boss's stats and its look. With a pool the fight
// starts in arena mode: the pool is the boss's health, the clock is the
// pool's TimeLeft and the pool's hitters have already grown it.
func NewFight(bossFighter Fighter, opts Options) *Fight {
	f := &Fight{
		rng:         rand.New(rand.NewSource(opts.Seed)),
		practice:    opts.Practice,
		pool:        opts.Pool,
		bossFighter: bossFighter,
		players:     map[string]*player{},
		gone:        map[string]*player{},
		byID:        map[int]*player{},
		hitOnce:     map[string]bool{},
		dealtSince:  map[string]float64{},
		remainder:   map[string]float64{},
	}
	f.reset()
	if p := opts.Pool; p != nil {
		f.boss.MaxHP = p.MaxHP
		f.boss.HP = math.Max(0, p.MaxHP-p.Dealt)
		f.timeLeft = p.TimeLeft
		for _, id := range p.Hitters {
			f.hitOnce[id] = true
		}
	}
	return f
}

func (f *Fight) id() int { f.nextID++; return f.nextID }

func (f *Fight) reset() {
	def := f.bossFighter.Card
	if f.practice && f.rounds > 0 {
		def = f.randomGrimm()
	}
	f.rounds++
	if def == nil {
		def = &cards.Card{ID: "unknown", Name: "Grimm"}
	}
	f.bossCard = def.ID
	st := cards.ComputeStats(def, f.bossFighter.Level, f.bossFighter.IV, f.bossFighter.Rarity, f.bossFighter.Buffs)
	b := &boss{
		Card: def.ID, Name: def.Name, Body: cards.BodyOf(def), Palette: cards.PaletteOf(def),
		Pos: vec{worldW / 2, worldH/2 - 40}, Face: vec{0, 1},
		damage: float64(st.Damage), armor: float64(st.Armor),
		state: "idle", timer: 2,
	}
	b.R = map[string]float64{"beast": 30, "flyer": 30, "giant": 42}[b.Body]
	f.hitOnce = map[string]bool{}
	b.MaxHP = bossBaseHP
	b.HP = b.MaxHP
	f.boss = b
	f.teles, f.projs = nil, nil
	f.phase, f.timeLeft = "fight", fightTime
	// The rng is consumed in wire id order, so a seed picks the same round
	// every time.
	for _, p := range f.playersSorted() {
		f.respawn(p, 1)
	}
}

// playersSorted lists the active fighters in wire id order, so anything
// iterating them (respawns, event order) is deterministic.
func (f *Fight) playersSorted() []*player {
	out := make([]*player, 0, len(f.players))
	for _, p := range f.players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Join puts a fighter in the fight, keyed by PlayerID. A player who left
// rejoins with their health, cooldowns and damage kept; so does a second
// connection from the same player (the hub closes the old socket).
func (f *Fight) Join(p Fighter) (id int, rejoined bool) {
	if old := f.players[p.PlayerID]; old != nil {
		return old.ID, true
	}
	if old := f.gone[p.PlayerID]; old != nil {
		delete(f.gone, p.PlayerID)
		f.players[p.PlayerID] = old
		f.byID[old.ID] = old
		return old.ID, true
	}
	def := p.Card
	if def == nil {
		def = &cards.Card{ID: "unknown", Name: p.Name}
	}
	st := cards.ComputeStats(def, p.Level, p.IV, p.Rarity, p.Buffs)
	pl := &player{
		ID: f.id(), PlayerID: p.PlayerID, Name: p.Name, Card: def.ID,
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
	f.respawn(pl, 1)
	f.players[p.PlayerID] = pl
	f.byID[pl.ID] = pl
	return pl.ID, false
}

// Leave removes a player's body from the fight; their damage dealt stays
// counted, and Join brings them back with their state.
func (f *Fight) Leave(playerID string) {
	p := f.players[playerID]
	if p == nil {
		return
	}
	delete(f.players, playerID)
	delete(f.byID, p.ID)
	f.gone[playerID] = p
}

// Players counts the active players.
func (f *Fight) Players() int { return len(f.players) }

// DamageSince reports each player's damage since the previous call, in
// whole units; the sub-unit remainder is kept for the next call, so two
// hits of 10.6 report 10 then 11, never dropping the fractions.
func (f *Fight) DamageSince() map[string]int {
	out := make(map[string]int, len(f.dealtSince))
	for id, d := range f.dealtSince {
		total := d + f.remainder[id]
		out[id] = int(total)
		f.remainder[id] = total - math.Trunc(total)
	}
	f.dealtSince = map[string]float64{}
	return out
}

// TakeGrowth reports how many times the pool grew since the previous call:
// each new hitter raised the boss's MaxHP by bossHPPerPlayer locally, and
// the hub flushes that many per-player raises to the arena row.
func (f *Fight) TakeGrowth() int {
	g := f.growths
	f.growths = 0
	return g
}

// SetPool applies the database's truth after a flush: the boss's max
// health and current health, without touching the fight's phase.
func (f *Fight) SetPool(maxHP, dealt float64) {
	f.boss.MaxHP = maxHP
	f.boss.HP = math.Max(0, maxHP-dealt)
}

// End ends an arena fight: the phase settles on won or lost, the telegraphs
// clear and no input or damage lands afterwards. The hub owns the end
// screen; the fight itself never resets.
func (f *Fight) End(won bool) {
	if won {
		f.phase = "won"
	} else {
		f.phase = "lost"
	}
	f.teles = nil
}

// Over reports whether an arena fight is finished: the hub flushes its last
// damage and stops the room once it is.
func (f *Fight) Over() bool {
	return f.pool != nil && f.phase != "fight"
}

func (f *Fight) respawn(p *player, hpFrac float64) {
	p.HP, p.Aura = p.MaxHP*hpFrac, p.MaxAura
	p.down, p.motion = 0, nil
	p.Pos = vec{worldW/2 + f.rng.Float64()*300 - 150, worldH - wall - 40}
	p.Face = vec{0, -1}
}

// --- input ---------------------------------------------------------------

// Input applies one client input. Hostile ones are refused: a non-finite
// input is dropped whole, out-of-range directions are normalised to length
// ≤ 1, and bad skill indexes are ignored. Movement speed is bounded by the
// tick itself, however many inputs arrive.
type Input struct {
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

func (f *Fight) Input(playerID string, in Input) {
	p := f.players[playerID]
	if p == nil {
		return
	}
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
		p.lastInput = in.Seq
	case "sk":
		aim, ok := dir(in.FX, in.FY)
		if !ok {
			return
		}
		f.inputSkill(p, in.I, aim)
	case "roll":
		f.inputRoll(p)
	case "sem":
		f.inputSemblance(p)
	}
}

func (f *Fight) inputSkill(p *player, i int, aim vec) {
	if f.phase != "fight" || p.down > 0 || p.motion != nil || i < 0 || i >= len(p.Skills) || p.cds[i] > 0 {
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
	case cards.SkillMelee:
		f.events = append(f.events, event{K: "slash", X: p.Pos.X, Y: p.Pos.Y, DX: p.Face.X, DY: p.Face.Y, ID: p.ID})
		b := f.boss
		to := b.Pos.sub(p.Pos)
		d := to.len()
		if d-b.R <= meleeRange+playerRadius && p.Face.angleTo(to) <= meleeArc/2+math.Atan2(b.R, d) {
			f.hitBoss(p, dmg)
		}
	case cards.SkillRanged:
		f.projs = append(f.projs, &projectile{ID: f.id(), Owner: p.ID, Pos: p.Pos.add(p.Face.mul(playerRadius + 4)), Vel: p.Face.mul(projSpeed), Life: projLife, Dmg: dmg * 0.75})
	case cards.SkillDash:
		p.motion = &motion{dir: p.Face, total: dashTime, dist: dashDistance, invuln: true, dmg: dmg * 1.2}
		f.events = append(f.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	}
}

func (f *Fight) inputRoll(p *player) {
	if f.phase != "fight" || p.down > 0 || p.motion != nil || p.rollCD > 0 {
		return
	}
	d := p.Move
	if d.len() < 0.1 {
		d = p.Face
	}
	p.rollCD = rollCooldown
	p.motion = &motion{dir: d.norm(), total: rollTime, dist: rollDistance, invuln: true, hit: true}
	f.events = append(f.events, event{K: "roll", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
}

func (f *Fight) inputSemblance(p *player) {
	if f.phase != "fight" || p.down > 0 || p.charge < semblanceFull {
		return
	}
	p.charge = 0
	p.anim, p.animT = "attack", 0.35
	f.events = append(f.events, event{K: "sem", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	if f.boss.Pos.dist(p.Pos)-f.boss.R <= semblanceR {
		f.hitBoss(p, float64(p.semPower)*p.damage/50*2.5)
	}
	// Healing semblances heal everyone around; the others still patch up a little.
	heal := 0.12
	if p.semHeal > 0 {
		heal = 0.25 + float64(p.semHeal)/400
	}
	for _, o := range f.playersSorted() {
		if o.down == 0 && o.Pos.dist(p.Pos) <= semblanceR*1.5 {
			amt := o.MaxHP * heal
			o.HP = math.Min(o.MaxHP, o.HP+amt)
			f.events = append(f.events, event{K: "heal", X: o.Pos.X, Y: o.Pos.Y - 20, N: int(amt), ID: o.ID})
		}
	}
}

// --- simulation ----------------------------------------------------------

func (f *Fight) hitBoss(p *player, raw float64) {
	b := f.boss
	dmg := raw * 100 / (100 + b.armor) * (0.9 + f.rng.Float64()*0.2)
	if f.phase != "fight" || dmg <= 0 {
		return
	}
	// The pool grows the first time each distinct player deals damage, and
	// never shrinks: alts cannot farm it by leaving. The arena's first
	// hitter (or one already counted by the database) does not grow it.
	if !f.hitOnce[p.PlayerID] {
		f.hitOnce[p.PlayerID] = true
		if len(f.hitOnce) > 1 {
			frac := b.HP / b.MaxHP
			b.MaxHP += bossHPPerPlayer
			b.HP = b.MaxHP * frac
			f.growths++
		}
	}
	b.HP = math.Max(0, b.HP-dmg)
	b.flash = 0.08
	p.dealt += dmg
	f.dealtSince[p.PlayerID] += dmg
	p.charge = math.Min(semblanceFull, p.charge+dmg*chargePerDmg)
	f.events = append(f.events, event{K: "hit", X: b.Pos.X + f.rng.Float64()*30 - 15, Y: b.Pos.Y - b.R, N: int(dmg), ID: p.ID})
	// In arena mode the database decides the win (the hub flushes as soon
	// as the pool looks empty, then calls End): the boss stays at 0 and
	// keeps taking damage until then, so whole-unit rounding never leaves
	// the arena a hair short of won.
	if b.HP <= 0 && f.pool == nil {
		f.phase, f.phaseT = "won", endScreenTime
		f.teles = nil
	}
}

// PoolEmpty reports whether the boss's health reached 0: in arena mode the
// hub flushes right away when it does.
func (f *Fight) PoolEmpty() bool { return f.boss.HP <= 0 }

func (f *Fight) hurtPlayer(p *player, raw float64) {
	if p.down > 0 || (p.motion != nil && p.motion.invuln) {
		return
	}
	dmg := raw * 100 / (100 + p.armor)
	p.sinceHit = 0
	absorbed := math.Min(p.Aura, dmg)
	p.Aura -= absorbed
	p.HP -= dmg - absorbed
	f.events = append(f.events, event{K: "hurt", X: p.Pos.X, Y: p.Pos.Y - 20, N: int(dmg), ID: p.ID})
	if p.HP <= 0 {
		p.HP, p.down, p.motion = 0, knockoutTime, nil
		f.events = append(f.events, event{K: "down", X: p.Pos.X, Y: p.Pos.Y, ID: p.ID})
	}
}

func (f *Fight) collide(p vec, r float64) vec {
	for _, c := range pillars {
		p = pushOut(p, r, c)
	}
	p = pushOut(p, r, circle{f.boss.Pos, f.boss.R})
	return clampToWorld(p, r)
}

// Step advances the simulation by dt seconds (the hub ticks at 1/tickRate).
// Events raised so far are cleared here, not by Snapshot: the snapshot sent
// after each step carries the events of that step and of the inputs applied
// since the previous one.
func (f *Fight) Step(dt float64) {
	f.events = append(f.events[:0], f.events[f.sent:]...)
	defer func() { f.sent = len(f.events) }()
	f.ticks++
	if f.phase != "fight" {
		// Practice rounds cycle back to a fresh fight; an arena fight stays
		// won or lost: the database owns the outcome and the hub closes it.
		if f.pool == nil {
			f.phaseT -= dt
			if f.phaseT <= 0 {
				f.reset()
			}
		}
		return
	}
	f.timeLeft -= dt
	if f.timeLeft <= 0 {
		f.phase, f.phaseT, f.teles = "lost", endScreenTime, nil
		return
	}
	for _, p := range f.playersSorted() {
		f.stepPlayer(p, dt)
	}
	f.stepProjectiles(dt)
	f.stepBoss(dt)
	f.stepTelegraphs(dt)
}

func (f *Fight) stepPlayer(p *player, dt float64) {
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
			f.respawn(p, 0.6)
		}
		return
	}
	p.sinceHit += dt
	if p.sinceHit > auraRegenDelay {
		p.Aura = math.Min(p.MaxAura, p.Aura+p.MaxAura*auraRegenRate*dt)
	}
	if m := p.motion; m != nil {
		step := m.dist / m.total * dt
		p.Pos = f.collide(p.Pos.add(m.dir.mul(step)), playerRadius)
		if !m.hit && p.Pos.dist(f.boss.Pos) <= f.boss.R+playerRadius+8 {
			m.hit = true
			f.hitBoss(p, m.dmg)
		}
		m.t += dt
		if m.t >= m.total {
			p.motion = nil
		}
		return
	}
	if p.Move.len() > 0 {
		p.Pos = f.collide(p.Pos.add(p.Move.mul(p.speed*dt)), playerRadius)
		if p.anim == "idle" {
			p.anim = "walk"
		}
	}
}

func (f *Fight) stepProjectiles(dt float64) {
	keep := f.projs[:0]
	for _, pr := range f.projs {
		pr.Pos = pr.Pos.add(pr.Vel.mul(dt))
		pr.Life -= dt
		hit := pr.Pos.dist(f.boss.Pos) <= f.boss.R+6
		if hit {
			if p := f.byID[pr.Owner]; p != nil {
				f.hitBoss(p, pr.Dmg)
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
	f.projs = keep
}

func (f *Fight) alivePlayers() []*player {
	var out []*player
	for _, p := range f.players {
		if p.down <= 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
