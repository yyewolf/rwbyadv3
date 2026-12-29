package live

import (
	"math"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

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

// Fight is one arena room's live simulation: the shared combat World plus
// the arena's own rules — the boss, its health pool, the clock and the
// practice rounds. Pure, no I/O; the hub steps it at 20 Hz and sends
// snapshots to the clients.
type Fight struct {
	*World

	pool     *Pool // non-nil in arena mode
	practice bool
	phase    string
	phaseT   float64
	timeLeft float64
	rounds   int

	boss        *enemy // == enemies[0]
	bossFighter Fighter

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
		pool:        opts.Pool,
		practice:    opts.Practice,
		phase:       "fight",
		bossFighter: bossFighter,
		hitOnce:     map[string]bool{},
		dealtSince:  map[string]float64{},
		remainder:   map[string]float64{},
	}
	f.World = newWorld(opts.Seed, arenaFloor{}, f)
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

func (f *Fight) reset() {
	def := f.bossFighter.Card
	if f.practice && f.rounds > 0 {
		def = f.randomGrimm()
	}
	f.rounds++
	if def == nil {
		def = &cards.Card{ID: "unknown", Name: "Grimm"}
	}
	b := newEnemy(0, def, f.bossFighter.Level, f.bossFighter.IV, f.bossFighter.Rarity, "boss")
	b.Pos = vec{worldW / 2, worldH/2 - 40}
	b.Face = vec{0, 1}
	f.hitOnce = map[string]bool{}
	b.MaxHP = bossBaseHP
	b.HP = b.MaxHP
	f.boss = b
	f.enemies = []*enemy{b}
	f.teles, f.projs = nil, nil
	f.phase, f.timeLeft = "fight", fightTime
	// The rng is consumed in wire id order, so a seed picks the same round
	// every time.
	for _, p := range f.playersSorted() {
		f.respawn(p, 1)
	}
}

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
// health and current health, without touching the fight's phase. What was
// dealt while the flush was under way is not in the row yet: it stays off the
// bar.
func (f *Fight) SetPool(maxHP, dealt float64) {
	for _, d := range f.dealtSince {
		dealt += d
	}
	f.boss.MaxHP = maxHP + float64(f.growths)*bossHPPerPlayer
	f.boss.HP = math.Max(0, f.boss.MaxHP-dealt)
}

// Requeue takes back what a failed flush could not save.
func (f *Fight) Requeue(damage map[string]int, grow int) {
	for id, d := range damage {
		f.dealtSince[id] += float64(d)
	}
	f.growths += grow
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

// PoolEmpty reports whether the boss's health reached 0: in arena mode the
// hub flushes right away when it does.
func (f *Fight) PoolEmpty() bool { return f.boss.HP <= 0 }

// hasPendingDamage reports whether the fight holds damage or pool growth
// not yet flushed. It is called under the room mutex.
func (f *Fight) hasPendingDamage() bool {
	return len(f.dealtSince) > 0 || f.growths > 0
}

// Step advances the simulation by dt seconds (the hub ticks at 1/tickRate).
// Events raised so far are cleared here, not by Snapshot: the snapshot sent
// after each step carries the events of that step and of the inputs applied
// since the previous one.
func (f *Fight) Step(dt float64) {
	f.beginStep(dt)
	defer f.endStep()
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
	f.stepCombat(dt)
}

// --- the arena's rules -----------------------------------------------------

func (f *Fight) fighting() bool { return f.phase == "fight" }

// beforeHit grows the pool the first time each distinct player deals
// damage, and never shrinks it: alts cannot farm it by leaving. The
// arena's first hitter (or one already counted by the database) does not
// grow it.
func (f *Fight) beforeHit(p *player, e *enemy) {
	if f.hitOnce[p.PlayerID] {
		return
	}
	f.hitOnce[p.PlayerID] = true
	if len(f.hitOnce) > 1 {
		frac := e.HP / e.MaxHP
		e.MaxHP += bossHPPerPlayer
		e.HP = e.MaxHP * frac
		f.growths++
	}
}

func (f *Fight) afterHit(p *player, e *enemy, dmg float64) {
	f.dealtSince[p.PlayerID] += dmg
	p.charge = math.Min(semblanceFull, p.charge+dmg*chargePerDmg)
	// In arena mode the database decides the win (the hub flushes as soon
	// as the pool looks empty, then calls End): the boss stays at 0 and
	// keeps taking damage until then, so whole-unit rounding never leaves
	// the arena a hair short of won. A practice round ends on the kill.
	if e.HP <= 0 && f.pool == nil {
		f.phase, f.phaseT = "won", endScreenTime
		f.teles = nil
	}
}

// playerDown does nothing: the arena respawns its downed fighters once
// their knockout timer runs out.
func (f *Fight) playerDown(p *player) {}

func (f *Fight) spawnPoint(p *player) vec {
	return vec{worldW/2 + f.rng.Float64()*300 - 150, worldH - wall - 40}
}
