package live

import (
	"math"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// enemy is one combatant on the other side: the arena's boss and the
// dungeon's Grimm share this shape. Behavior picks how it acts ("boss"
// today, the dungeon's lighter behaviours later); Flying lets a flyer
// cross pits once the floors have them.
type enemy struct {
	ID            int // short wire id, echoed in snapshots
	Card          string
	Name          string
	Body          string
	Palette       []string
	Pos, Face     vec
	R             float64
	HP, MaxHP     float64
	damage, armor float64

	Behavior string // "boss", "beast", "flyer", "giant"
	Flying   bool

	wake float64 // seconds before it may act (spawn delay)
	dead bool    // set by the mode on a kill; dead enemies are skipped

	state  string // idle, wind, charge
	timer  float64
	target int
	charge *motion
	flash  float64
	rot    int

	// What a dungeon adds: its kind's signature move, and the stagger.
	Elite  bool
	move   *grimmMove
	moveCD float64
	pace   float64 // of its body's usual speed
	meek   bool    // only ever uses its signature
	under  bool    // burrowed: out of reach until it comes up
	raging bool    // a boss past half health
	caller int     // the wire id of the Grimm that called it, if any
	poise  float64 // stagger built up by the player's hits
	reel   float64 // seconds left staggered
	steady float64 // seconds before it can be staggered again
}

// airborne reports whether pits mean nothing to it right now.
func (e *enemy) airborne() bool {
	return e.Flying || (e.charge != nil && e.charge.air)
}

// newEnemy builds an enemy from a card definition: its look and its
// ComputeStats damage and armor. Health is the caller's — the arena's
// pool owns the boss's, and the dungeon scales its Grimm's.
func newEnemy(id int, def *cards.Card, level int64, iv float64, rarity int, behavior string) *enemy {
	if def == nil {
		def = &cards.Card{ID: "unknown", Name: "Grimm"}
	}
	st := cards.ComputeStats(def, level, iv, rarity, 0)
	e := &enemy{
		ID:       id,
		Card:     def.ID,
		Name:     def.Name,
		Body:     cards.BodyOf(def),
		Palette:  cards.PaletteOf(def),
		damage:   float64(st.Damage),
		armor:    float64(st.Armor),
		Behavior: behavior,
		state:    "idle",
		timer:    2,
		Flying:   behavior == "flyer",
		pace:     1,
	}
	e.R = map[string]float64{"beast": 30, "flyer": 30, "giant": 42}[e.Body]
	return e
}

// stepEnemy advances one enemy: its flash fades, it waits out its spawn
// delay, then its behaviour acts.
func (w *World) stepEnemy(e *enemy, dt float64) {
	e.flash = math.Max(0, e.flash-dt)
	if e.wake > 0 {
		e.wake = math.Max(0, e.wake-dt)
		return
	}
	switch e.Behavior {
	case "boss":
		w.stepBoss(e, dt)
	default:
		// The dungeon's beast, flyer and giant behaviours (run_enemies.go).
		w.stepGrimm(e, dt)
	}
}
