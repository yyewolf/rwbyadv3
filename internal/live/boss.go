package live

import (
	"math"
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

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

// stepBoss is the boss behaviour: it charges when its telegraph lands,
// stalks its target and cycles its attack patterns. The dungeon reuses it
// for its boss rooms.
func (w *World) stepBoss(b *enemy, dt float64) {
	alive := w.alivePlayers()

	b.moveCD = math.Max(0, b.moveCD-dt)
	if b.charge != nil && b.charge.hits == nil {
		// A signature's leap moves itself; its telegraph does the hurting.
		w.stepCharge(b, dt)
		return
	}
	if m := b.charge; m != nil {
		b.Pos = w.solids.Confine(b.Pos.add(m.dir.mul(m.dist/m.total*dt)), b.R)
		for _, p := range alive {
			if !m.hits[p.ID] && p.Pos.dist(b.Pos) <= b.R+playerRadius {
				m.hits[p.ID] = true
				w.hurtPlayer(p, b.damage*1.5)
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
	target := w.byID[b.target]
	if target == nil || target.down > 0 {
		target = alive[w.rng.Intn(len(alive))]
		b.target = target.ID
	}
	to := target.Pos.sub(b.Pos)
	if b.state == "idle" {
		b.Face = to.norm()
		if to.len() > b.R+90 {
			b.Pos = w.solids.Confine(b.Pos.add(b.Face.mul(bossMoveSpeed*dt)), b.R)
		}
	}
	b.timer -= dt
	if b.timer > 0 || b.state == "wind" {
		return
	}
	// Past half health a dungeon's boss mixes its kind's signature in.
	if b.raging && w.useSignature(b) {
		return
	}
	w.bossAttack(b, target, alive)
}

func (w *World) bossAttack(b *enemy, target *player, alive []*player) {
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
	b.rot += 1 + w.rng.Intn(2)

	switch pat {
	case "slam":
		w.tele(b, &telegraph{Kind: "circle", X: target.Pos.X, Y: target.Pos.Y, R: 75, Total: 1.1, mult: 1.6})
	case "cone":
		w.tele(b, &telegraph{Kind: "cone", X: b.Pos.X, Y: b.Pos.Y, DX: d.X, DY: d.Y, R: 230, Arc: 80 * math.Pi / 180, Total: 0.95, mult: 1.4})
	case "ring":
		w.tele(b, &telegraph{Kind: "circle", X: b.Pos.X, Y: b.Pos.Y, R: 170, Total: 1.5, mult: 1.8})
	case "donut":
		w.tele(b, &telegraph{Kind: "ring", X: b.Pos.X, Y: b.Pos.Y, R: 90, R2: 320, Total: 1.6, mult: 1.6})
	case "rain":
		n := 3
		if w.enraged(b) {
			n = 5
		}
		for i := 0; i < n; i++ {
			p := alive[w.rng.Intn(len(alive))].Pos
			off := vec{w.rng.Float64()*120 - 60, w.rng.Float64()*120 - 60}
			if i == 0 {
				off = vec{}
			}
			c := w.solids.Confine(p.add(off), 0)
			w.tele(b, &telegraph{Kind: "circle", X: c.X, Y: c.Y, R: 55, Total: 1.2 + float64(i)*0.15, mult: 1.2})
		}
	case "charge":
		length := math.Min(380, target.Pos.dist(b.Pos)+120)
		t := &telegraph{Kind: "line", X: b.Pos.X, Y: b.Pos.Y, DX: d.X, DY: d.Y, R: length, W: b.R * 2, Total: 1.0, mult: 0}
		t.after = func() { b.charge = &motion{dir: d, total: 0.3, dist: length - b.R, hits: map[int]bool{}} }
		w.tele(b, t)
	}
}
