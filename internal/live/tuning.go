package live

import (
	"math"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Tuning knobs. Everything about how the arena feels lives here, carried
// over from cmd/arenaproto/sim.go. Only the fighters' level, IV and rarity
// come from their real cards, not from here.
const (
	tickRate = 20
	worldW   = 960.0
	worldH   = 640.0
	wall     = 24.0

	playerRadius   = 12.0
	baseMoveSpeed  = 150.0 // px/s, plus speedPerStat × the card's speed stat
	speedPerStat   = 1.5
	rollDistance   = 148.0
	rollTime       = 0.25
	rollCooldown   = 2.5
	cooldownGrace  = 0.05 // an input this early still counts; the wait is added to the next
	meleeRange     = 58.0
	meleeArc       = 110.0 * math.Pi / 180
	projSpeed      = 520.0
	projLife       = 0.9
	dashDistance   = 167.0
	dashTime       = 0.2
	knockoutTime   = 6.0
	auraRegenDelay = 3.0
	auraRegenRate  = 0.10 // of max aura per second
	semblanceFull  = 100.0
	chargePerDmg   = 100.0 / 1400
	semblanceR     = 120.0

	// The pool's units are the arenas': the row's constants are the truth,
	// so a rebuilt fight and a flush always agree.
	bossBaseHP      = arenas.PoolBase
	bossHPPerPlayer = arenas.PoolPerPlayer
	bossMoveSpeed   = 70.0
	fightTime       = 240.0
	endScreenTime   = 8.0

	spreadAngle = 9.0 * math.Pi / 180 // between two pellets of a spread
	spreadMult  = 0.36                // each pellet's share of the skill
	pierceMult  = 0.65

	practiceIV     = 70.0 // the practice boss's individual value
	practiceRarity = 2    // and its rarity, both like the prototype's
)

// meleeForm is what a melee shape changes: its reach and arc, its damage and
// stagger as multiples of the skill's, and how far it shoves a Grimm.
type meleeForm struct {
	reach, arc, mult, stun, push float64
}

var meleeForms = map[cards.SkillShape]meleeForm{
	cards.ShapeSlash: {reach: meleeRange, arc: meleeArc, mult: 1, stun: 1},
	cards.ShapeJab:   {reach: 84, arc: 50 * math.Pi / 180, mult: 1.1, stun: 0.8},
	cards.ShapeSweep: {reach: 62, arc: 200 * math.Pi / 180, mult: 0.9, stun: 1},
	cards.ShapeHeavy: {reach: 64, arc: 90 * math.Pi / 180, mult: 1.1, stun: 1.8, push: 34},
}
