package live

import (
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// grimmMove is a Grimm's signature: the attack only its kind makes, on top
// of what its body does (run_enemies.go). near and far bound the distance to
// the player it is used at, every is the pause between two uses. use reports
// false when the Grimm has no reason to act now, and the body goes on.
type grimmMove struct {
	name      string
	near, far float64
	every     float64
	use       func(w *World, e *enemy, target *player) bool
}

// grimmKind is what sets one Grimm apart from others of its body.
type grimmKind struct {
	move *grimmMove
	hp   float64 // of its body's usual health
	pace float64 // of its body's usual speed
	r    float64 // radius, 0 for its body's
	meek bool    // only ever uses its signature
}

// grimmKinds holds every Grimm a dungeon can spawn, by card id. A Grimm
// missing here still fights, with its body's attack alone.
var grimmKinds = map[string]grimmKind{
	// The Grimm players collect.
	"beowolf":              {hp: 1, pace: 1.1, move: &grimmMove{"leap", 110, 340, 5, useLeap}},
	"boarbatusk":           {hp: 1, pace: 1, move: &grimmMove{"roll", 90, 420, 5.5, useRoll}},
	"sabyr":                {hp: 0.9, pace: 1.2, move: &grimmMove{"double pounce", 80, 300, 6, usePounces}},
	"nevermore":            {hp: 1, pace: 1, move: &grimmMove{"feather fan", 0, 420, 5, useFeathers}},
	"teryx":                {hp: 1, pace: 1.1, move: &grimmMove{"swoop", 80, 420, 5.5, useSwoop}},
	"wyvern":               {hp: 1.1, pace: 0.9, move: &grimmMove{"spawn", 0, 600, 8, useSpawn}},
	"petra-geist":          {hp: 1.1, pace: 0.8, move: &grimmMove{"rock ball", 0, 480, 5, useRock}},
	"nuckelavee":           {hp: 1, pace: 1, move: &grimmMove{"long arms", 90, 270, 5, useArms}},
	"queen-lancer":         {hp: 0.9, pace: 1.1, move: &grimmMove{"stingers", 90, 460, 5.5, useStingers}},
	"regular-deathstalker": {hp: 1, pace: 1, move: &grimmMove{"sting", 60, 210, 5, useSting}},
	"cenitaur":             {hp: 1, pace: 1.1, move: &grimmMove{"rupture", 80, 340, 5.5, useRupture}},

	// The Grimm only a dungeon has.
	"creep":    {hp: 0.45, pace: 1.35, r: 20, meek: true, move: &grimmMove{"burst", 0, 62, 0, useBurst}},
	"ursa":     {hp: 1.4, pace: 0.8, r: 36, move: &grimmMove{"double swipe", 0, 120, 4.5, useSwipes}},
	"centinel": {hp: 0.9, pace: 1, r: 26, move: &grimmMove{"burrow", 110, 500, 5, useBurrow}},
	"apathy":   {hp: 1.1, pace: 0.55, r: 24, move: &grimmMove{"scream", 0, 170, 6.5, useScream}},
	"seer":     {hp: 0.85, pace: 0.8, r: 24, move: &grimmMove{"closing ring", 0, 420, 5.5, useRing}},
	"beringel": {hp: 1.2, pace: 1.2, r: 44, move: &grimmMove{"ground pound", 100, 380, 6.5, usePound}},
}

// wildGrimm are the Grimm only a dungeon has: no card, no art, so nobody can
// pull, own or trade one. The client draws them by id (sprites.ts).
var wildGrimm = map[string]*cards.Card{
	"creep":    wild("creep", "Creep", "beast", 170, 15, 46),
	"ursa":     wild("ursa", "Ursa", "beast", 185, 30, 46),
	"centinel": wild("centinel", "Centinel", "beast", 165, 25, 47),
	"apathy":   wild("apathy", "Apathy", "beast", 170, 10, 40),
	"seer":     wild("seer", "Seer", "flyer", 160, 10, 46),
	"beringel": wild("beringel", "Beringel", "giant", 180, 25, 48),
}

func wild(id, name, body string, health, armor, damage int) *cards.Card {
	c := &cards.Card{ID: id, Name: name, Type: cards.CardTypeGrimm, Look: &cards.Look{Body: body}}
	c.BaseStats.Health, c.BaseStats.Armor, c.BaseStats.Damage = health, armor, damage
	return c
}

// dungeonGrimm lists the ids of every Grimm keep accepts, card or wild,
// sorted so a room's seed always picks the same one.
func dungeonGrimm(keep func(def *cards.Card) bool) []string {
	var ids []string
	for id, def := range cards.Cards {
		if def != nil && def.Parent == nil && def.Type == cards.CardTypeGrimm && keep(def) {
			ids = append(ids, id)
		}
	}
	for id, def := range wildGrimm {
		if keep(def) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func grimmDef(id string) *cards.Card {
	if def := wildGrimm[id]; def != nil {
		return def
	}
	return cards.Cards[id]
}

// grimmForBody picks the Grimm of a spawn marker: a beast for `g`, a giant
// for `G`, a flyer for `f`.
func grimmForBody(rng *rand.Rand, body string) *cards.Card {
	ids := dungeonGrimm(func(def *cards.Card) bool { return cards.BodyOf(def) == body })
	if len(ids) == 0 {
		return randomGrimm(rng)
	}
	return grimmDef(ids[rng.Intn(len(ids))])
}

// bossGrimm picks the boss room's Grimm: any card Grimm with attacks, or a
// wild one big enough to hold a room alone.
func bossGrimm(rng *rand.Rand) *cards.Card {
	ids := dungeonGrimm(func(def *cards.Card) bool {
		return len(def.Attacks) > 0 || def.ID == "ursa" || def.ID == "beringel"
	})
	if len(ids) == 0 {
		return nil
	}
	return grimmDef(ids[rng.Intn(len(ids))])
}
