package cards

import (
	"fmt"
	"image"
	_ "image/png"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// SkillKind is how an attack behaves in the arena: a close-range slash, a
// projectile, or a short movement the fighter controls.
type SkillKind string

const (
	SkillMelee  SkillKind = "melee"
	SkillRanged SkillKind = "ranged"
	SkillDash   SkillKind = "dash"
)

var (
	dashWords   = []string{"rush", "lunge", "leap", "dash", "charge", "dive", "pounce", "tackle", "blitz", "sprint"}
	rangedWords = []string{"shot", "shoot", "fire", "snipe", "bullet", "arrow", "blast", "bolt", "gun", "beam", "missile", "laser", "throw", "volley", "cannon", "flare", "ice", "glyph", "spear", "rocket"}
)

func classify(name string) SkillKind {
	n := strings.ToLower(name)
	for _, w := range dashWords {
		if strings.Contains(n, w) {
			return SkillDash
		}
	}
	for _, w := range rangedWords {
		if strings.Contains(n, w) {
			return SkillRanged
		}
	}
	return SkillMelee
}

// skillKinds are the kinds the card data may declare.
var skillKinds = map[SkillKind]bool{
	SkillMelee:  true,
	SkillRanged: true,
	SkillDash:   true,
}

// AttackKind classifies an attack: the card data's kind when valid, else the
// heuristic from its name.
func AttackKind(a *Attack) SkillKind {
	if skillKinds[a.Kind] {
		return a.Kind
	}
	return classify(a.Name)
}

// SkillShape is the form of a melee or ranged attack in the arena and the
// dungeon: who it reaches and how hard it staggers.
type SkillShape string

const (
	ShapeSlash  SkillShape = "slash"  // the plain arc
	ShapeJab    SkillShape = "jab"    // long and narrow
	ShapeSweep  SkillShape = "sweep"  // wide, a little weaker
	ShapeHeavy  SkillShape = "heavy"  // staggers and knocks back
	ShapeShot   SkillShape = "shot"   // the plain projectile
	ShapeSpread SkillShape = "spread" // three pellets in a fan
	ShapePierce SkillShape = "pierce" // goes through everything in line
)

var (
	heavyWords  = []string{"smash", "slam", "hammer", "crush", "stomp", "haymaker", "bludgeon", "heavy"}
	jabWords    = []string{"stab", "jab", "pierc", "thrust", "lance", "sting", "fencing", "riposte", "javelin"}
	sweepWords  = []string{"sweep", "spin", "whirl", "roundhouse", "scythe", "whip", "tornado", "crescent"}
	spreadWords = []string{"mini-gun", "submachine", "bullets", "shots", "blunderbuss", "rockets", "blasts", "mini gun"}
	pierceWords = []string{"snip", "headshot", "head shot", "laser", "beam", "spear", "bolt", "rifle", "arrow"}
)

func hasWord(name string, words []string) bool {
	n := strings.ToLower(name)
	for _, w := range words {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// AttackShape reads an attack's shape from its name, then from its duel
// stats: a long cooldown hits heavy, a fast attack jabs, a strong stun
// sweeps. A dash has no shape.
func AttackShape(a *Attack) SkillShape {
	switch AttackKind(a) {
	case SkillMelee:
		switch {
		case a.Power <= 0:
			return ShapeSlash // a guard or a heal: its name says nothing of a hit
		case hasWord(a.Name, heavyWords):
			return ShapeHeavy
		case hasWord(a.Name, jabWords):
			return ShapeJab
		case hasWord(a.Name, sweepWords):
			return ShapeSweep
		case a.Cooldown >= 3:
			return ShapeHeavy
		case a.Speed >= 28:
			return ShapeJab
		case a.Stun >= 32:
			return ShapeSweep
		}
		return ShapeSlash
	case SkillRanged:
		switch {
		case hasWord(a.Name, spreadWords):
			return ShapeSpread
		case hasWord(a.Name, pierceWords):
			return ShapePierce
		}
		return ShapeShot
	}
	return ""
}

// Bodies are the shared pixel bodies the client draws: characters are
// light, heavy, caster or ranged; Grimm are beast, flyer or giant.
var bodyOverrides = map[string]string{
	"ruby": "light", "blake": "light", "neptune": "light", "sun": "light", "ilia": "light",
	"yang": "heavy", "nora": "heavy", "hazel": "heavy", "cardin": "heavy", "yatsuhashi": "heavy", "port": "heavy",
	"weiss": "caster", "ozpin": "caster", "glynda": "caster", "cinder": "caster", "salem": "caster", "raven": "caster", "winter": "caster", "kali": "caster",
	"penny": "ranged", "coco": "ranged", "mercury": "light", "emerald": "ranged", "roman": "ranged", "velvet": "ranged", "james": "ranged", "ironwood": "ranged",
}

func charBody(def *Card) string {
	for prefix, b := range bodyOverrides {
		if def.ID == prefix || strings.HasPrefix(def.ID, prefix+"-") {
			return b
		}
	}
	ranged := 0
	for _, a := range def.Attacks {
		if classify(a.Name) == SkillRanged {
			ranged++
		}
	}
	switch {
	case ranged >= 2:
		return "ranged"
	case def.BaseStats.Armor >= 25 || def.BaseStats.Health >= 175:
		return "heavy"
	case def.BaseStats.Healing >= def.BaseStats.Damage:
		return "caster"
	}
	return "light"
}

func grimmBody(id string) string {
	switch id {
	case "nevermore", "teryx", "wyvern", "petra-geist":
		return "flyer"
	case "nuckelavee", "queen-lancer", "regular-deathstalker", "cenitaur":
		return "giant"
	}
	return "beast"
}

// charBodies and grimmBodies are the bodies the card data may declare per type.
var (
	charBodies  = map[string]bool{"light": true, "heavy": true, "caster": true, "ranged": true}
	grimmBodies = map[string]bool{"beast": true, "flyer": true, "giant": true}
)

// BodyOf picks a card's arena body: the card data's body when valid for its
// type, else the hand-picked override, else the heuristic from its attacks and
// stats (characters) or its id (Grimm).
func BodyOf(def *Card) string {
	if def.Look != nil {
		bodies := charBodies
		if def.Type == CardTypeGrimm {
			bodies = grimmBodies
		}
		if bodies[def.Look.Body] {
			return def.Look.Body
		}
	}
	if def.Type == CardTypeGrimm {
		return grimmBody(def.ID)
	}
	return charBody(def)
}

// Hand-picked palettes for the main cast: hair, outfit, accent, skin.
var paletteOverrides = map[string][]string{
	"ruby":   {"#2b1d24", "#b3122e", "#1c1c22", "#f2d3c0"},
	"weiss":  {"#f2f4f8", "#9cc4e8", "#e8e8f0", "#f7e0d6"},
	"blake":  {"#1d1a24", "#3a3046", "#e6e1ea", "#f1d4c4"},
	"yang":   {"#f2c230", "#8a5a2b", "#f5e8c8", "#f2cfb5"},
	"jaune":  {"#f0d66a", "#e9e4d8", "#4a5a8a", "#f2d0b8"},
	"pyrrha": {"#c8401e", "#d7a53a", "#3a3a3a", "#f0c8a8"},
	"nora":   {"#e2763a", "#f0eee6", "#e87aa8", "#f3d2bc"},
	"ren":    {"#1c1c1c", "#2f7a4a", "#e05aa0", "#f0d2bd"},
	"penny":  {"#e0662a", "#e7e3cf", "#5ca83a", "#f4d8c6"},
	"qrow":   {"#3a3a40", "#8a2a2a", "#cfcfcf", "#e8c8b0"},
	"ozpin":  {"#c9c9c9", "#2a6a3a", "#1c1c1c", "#efd2bc"},
}

var (
	paletteMu    sync.Mutex
	paletteCache = map[string][]string{}
)

// paletteFor picks a card's colours: the hand-picked ones for the main cast,
// else the two most common saturated colours of its battle art.
func paletteFor(id string) []string {
	paletteMu.Lock()
	defer paletteMu.Unlock()
	if p, ok := paletteCache[id]; ok {
		return p
	}
	p := computePalette(id)
	paletteCache[id] = p
	return p
}

func computePalette(id string) []string {
	for prefix, p := range paletteOverrides {
		if id == prefix || strings.HasPrefix(id, prefix+"-") {
			return p
		}
	}
	fallback := []string{"#3a3040", "#5a4a7a", "#d0c8e0", "#f0d2bd"}
	r, err := GetEmbeddableImage(id, "battle", "png")
	if err != nil {
		return fallback
	}
	img, _, err := image.Decode(r)
	if err != nil {
		return fallback
	}

	// Bucket the pixels by hue and lightness, ignoring transparent, grey
	// and near-black/white ones, and keep the two biggest buckets.
	type bucket struct {
		n       int
		r, g, b int
	}
	buckets := map[int]*bucket{}
	bnds := img.Bounds()
	for y := bnds.Min.Y; y < bnds.Max.Y; y += 2 {
		for x := bnds.Min.X; x < bnds.Max.X; x += 2 {
			cr, cg, cb, ca := img.At(x, y).RGBA()
			if ca < 0x8000 {
				continue
			}
			R, G, B := float64(cr>>8), float64(cg>>8), float64(cb>>8)
			mx, mn := math.Max(R, math.Max(G, B)), math.Min(R, math.Min(G, B))
			if mx < 40 || mx-mn < 40 {
				continue
			}
			h := hue(R, G, B, mx, mn)
			key := int(h/30)*4 + int(mx/64)
			bk := buckets[key]
			if bk == nil {
				bk = &bucket{}
				buckets[key] = bk
			}
			bk.n++
			bk.r += int(R)
			bk.g += int(G)
			bk.b += int(B)
		}
	}
	var list []*bucket
	for _, b := range buckets {
		list = append(list, b)
	}
	if len(list) == 0 {
		return fallback
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	hex := func(b *bucket) string {
		return fmt.Sprintf("#%02x%02x%02x", b.r/b.n, b.g/b.n, b.b/b.n)
	}
	out := []string{hex(list[0]), hex(list[0]), fallback[2], fallback[3]}
	if len(list) > 1 {
		out[1] = hex(list[1])
	}
	if len(list) > 2 {
		out[2] = hex(list[2])
	}
	return out
}

func hue(r, g, b, mx, mn float64) float64 {
	d := mx - mn
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h
}

// paletteRe matches one #rrggbb colour.
var paletteRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validPalette(p []string) bool {
	if len(p) != 4 {
		return false
	}
	for _, c := range p {
		if !paletteRe.MatchString(c) {
			return false
		}
	}
	return true
}

// PaletteOf returns a card's four hex colours (hair, outfit, accent, skin):
// the card data's palette when valid, else the hand-picked ones for the main
// cast, else the two most common saturated colours of its battle art. Cached
// and safe for concurrent use.
func PaletteOf(def *Card) []string {
	if def.Look != nil && validPalette(def.Look.Palette) {
		return def.Look.Palette
	}
	return paletteFor(def.ID)
}
