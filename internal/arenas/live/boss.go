package live

import (
	"math"
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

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

// randomGrimm picks a practice boss: a random Grimm card with attacks.
// The cards are sorted first, so a seed picks the same Grimm every time.
func (f *Fight) randomGrimm() *cards.Card {
	if def := randomGrimm(f.rng); def != nil {
		return def
	}
	return f.bossFighter.Card
}

// randomGrimm picks a random Grimm card with attacks, in id order so a
// seed picks the same Grimm every time. Nil when the card library has none.
func randomGrimm(rng *rand.Rand) *cards.Card {
	var ids []string
	for id, def := range cards.Cards {
		if def == nil || def.Parent != nil || def.Type != cards.CardTypeGrimm || len(def.Attacks) == 0 {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	return cards.Cards[ids[rng.Intn(len(ids))]]
}

// enraged speeds the boss up once it is low.
func (f *Fight) enraged() bool { return f.boss.HP < f.boss.MaxHP*0.3 }

func (f *Fight) tele(t *telegraph) {
	t.ID = f.id()
	if f.enraged() {
		t.Total *= 0.8
	}
	t.T = t.Total
	f.teles = append(f.teles, t)
	f.boss.state = "wind"
}

func (f *Fight) stepBoss(dt float64) {
	b := f.boss
	b.flash = math.Max(0, b.flash-dt)
	alive := f.alivePlayers()

	if m := b.charge; m != nil {
		b.Pos = clampToWorld(b.Pos.add(m.dir.mul(m.dist/m.total*dt)), b.R)
		for _, p := range alive {
			if !m.hits[p.ID] && p.Pos.dist(b.Pos) <= b.R+playerRadius {
				m.hits[p.ID] = true
				f.hurtPlayer(p, b.damage*1.5)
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
	target := f.byID[b.target]
	if target == nil || target.down > 0 {
		target = alive[f.rng.Intn(len(alive))]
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
	f.bossAttack(target, alive)
}

func (f *Fight) bossAttack(target *player, alive []*player) {
	b := f.boss
	d := target.Pos.sub(b.Pos).norm()
	if d.len() == 0 {
		d = vec{0, 1}
	}
	b.Face = d
	patterns := map[string][]string{
		"beast": {"slam", "cone", "charge", "slam", "cone"},
		"flyer": {"rain", "charge", "rain", "ring"},
		"giant": {"ring", "donut", "cone", "slam", "charge"},
	}[b.Body]
	pat := patterns[b.rot%len(patterns)]
	b.rot += 1 + f.rng.Intn(2)

	switch pat {
	case "slam":
		f.tele(&telegraph{Kind: "circle", X: target.Pos.X, Y: target.Pos.Y, R: 75, Total: 1.1, mult: 1.6})
	case "cone":
		f.tele(&telegraph{Kind: "cone", X: b.Pos.X, Y: b.Pos.Y, DX: d.X, DY: d.Y, R: 230, Arc: 80 * math.Pi / 180, Total: 0.95, mult: 1.4})
	case "ring":
		f.tele(&telegraph{Kind: "circle", X: b.Pos.X, Y: b.Pos.Y, R: 170, Total: 1.5, mult: 1.8})
	case "donut":
		f.tele(&telegraph{Kind: "ring", X: b.Pos.X, Y: b.Pos.Y, R: 90, R2: 320, Total: 1.6, mult: 1.6})
	case "rain":
		n := 3
		if f.enraged() {
			n = 5
		}
		for i := 0; i < n; i++ {
			p := alive[f.rng.Intn(len(alive))].Pos
			off := vec{f.rng.Float64()*120 - 60, f.rng.Float64()*120 - 60}
			if i == 0 {
				off = vec{}
			}
			c := clampToWorld(p.add(off), 0)
			f.tele(&telegraph{Kind: "circle", X: c.X, Y: c.Y, R: 55, Total: 1.2 + float64(i)*0.15, mult: 1.2})
		}
	case "charge":
		length := math.Min(380, target.Pos.dist(b.Pos)+120)
		t := &telegraph{Kind: "line", X: b.Pos.X, Y: b.Pos.Y, DX: d.X, DY: d.Y, R: length, W: b.R * 2, Total: 1.0, mult: 0}
		t.after = func() { b.charge = &motion{dir: d, total: 0.3, dist: length - b.R, hits: map[int]bool{}} }
		f.tele(t)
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

func (f *Fight) stepTelegraphs(dt float64) {
	keep := f.teles[:0]
	for _, t := range f.teles {
		t.T -= dt
		if t.T > 0 {
			keep = append(keep, t)
			continue
		}
		if t.mult > 0 {
			for _, p := range f.playersSorted() {
				if inside(t, p.Pos, playerRadius) {
					f.hurtPlayer(p, f.boss.damage*t.mult)
				}
			}
		}
		f.events = append(f.events, event{K: "boom", X: t.X, Y: t.Y, ID: t.ID})
		if t.after != nil {
			t.after()
		}
	}
	f.teles = keep
	if len(f.teles) == 0 && f.boss.state == "wind" {
		f.boss.state = "idle"
		f.boss.timer = 0.7 + f.rng.Float64()*0.9
		if f.enraged() {
			f.boss.timer *= 0.6
		}
	}
}
