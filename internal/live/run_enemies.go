package live

import (
	"math"
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// grimmForBody picks a Grimm card whose body matches a spawn marker: a
// beast for `g`, a giant for `G`, a flyer for `f`. The ids are sorted
// first, so a room seed always picks the same Grimm. Nil-safe: any Grimm
// when the library has none of that body.
func grimmForBody(rng *rand.Rand, body string) *cards.Card {
	var ids []string
	for id, def := range cards.Cards {
		if def == nil || def.Parent != nil || def.Type != cards.CardTypeGrimm || cards.BodyOf(def) != body {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return randomGrimm(rng)
	}
	sort.Strings(ids)
	return cards.Cards[ids[rng.Intn(len(ids))]]
}

// nearestPlayer is the closest fighter still standing.
func nearestPlayer(alive []*player, from vec) *player {
	best := alive[0]
	for _, p := range alive[1:] {
		if p.Pos.dist(from) < best.Pos.dist(from) {
			best = p
		}
	}
	return best
}

// collideEnemy pushes an enemy's circle out of the room's solids; flyers
// ignore pits.
func (r *Run) collideEnemy(e *enemy, p vec) vec {
	return r.solids.Collide(p, e.R, e.Flying)
}

// stepGrimm advances one dungeon Grimm: the World's stepEnemy dispatches
// here for every behaviour that is not the arena boss.
func (w *World) stepGrimm(e *enemy, dt float64) {
	switch e.Behavior {
	case "beast":
		w.stepBeast(e, dt)
	case "flyer":
		w.stepFlyer(e, dt)
	case "giant":
		w.stepGiant(e, dt)
	}
}

// stepBeast walks at the nearest player, then winds up a short cone and
// lunges through it.
func (w *World) stepBeast(e *enemy, dt float64) {
	if m := e.charge; m != nil {
		e.Pos = w.solids.Collide(e.Pos.add(m.dir.mul(m.dist/m.total*dt)), e.R, e.Flying)
		m.t += dt
		if m.t >= m.total {
			e.charge = nil
		}
		return
	}
	alive := w.alivePlayers()
	if len(alive) == 0 {
		return
	}
	near := nearestPlayer(alive, e.Pos)
	to := near.Pos.sub(e.Pos)
	if e.state == "idle" && e.timer <= 0 && to.len() <= beastRange {
		d := to.norm()
		e.Face = d
		w.tele(e, &telegraph{
			Kind: "cone", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y,
			R: beastRange, Arc: beastArc, Total: beastWindup, mult: 1.0,
			after: func() {
				e.charge = &motion{dir: d, total: beastLungeTime, dist: beastLungeDist}
			},
		})
		return
	}
	if e.state == "idle" {
		e.Face = to.norm()
		e.Pos = w.solids.Collide(e.Pos.add(e.Face.mul(beastSpeed*dt)), e.R, e.Flying)
	}
	e.timer = math.Max(0, e.timer-dt)
}

// stepFlyer keeps its distance and fires a hostile projectile down a line
// telegraph. It never touches the ground, so pits mean nothing to it.
func (w *World) stepFlyer(e *enemy, dt float64) {
	if e.state == "wind" {
		return
	}
	alive := w.alivePlayers()
	if len(alive) == 0 {
		return
	}
	near := nearestPlayer(alive, e.Pos)
	to := near.Pos.sub(e.Pos)
	if e.timer <= 0 {
		dir := to.norm()
		if dir.len() < 0.01 {
			dir = vec{0, 1}
		}
		e.Face = dir
		w.tele(e, &telegraph{
			Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: dir.X, DY: dir.Y,
			R: math.Max(flyerNear, to.len()), W: flyerShotW, Total: flyerWindup, mult: 0,
			after: func() {
				w.projs = append(w.projs, &projectile{
					ID: w.id(), Owner: e.ID,
					Pos:  e.Pos.add(dir.mul(e.R + 4)),
					Vel:  dir.mul(flyerProjSpeed),
					Life: hostileProjLife, Dmg: e.damage * flyerDmgMult, Hostile: true,
				})
				// Already idle: the core's telegraph reset would cut the
				// flyer's cadence short, so its own clock stands.
				e.state = "idle"
				e.timer = flyerEvery
				if w.enraged(e) {
					e.timer *= 0.6
				}
			},
		})
		return
	}
	if d := to.len(); d < flyerNear || d > flyerFar {
		step := flyerSpeed * dt
		if d > flyerFar {
			e.Pos = w.solids.Collide(e.Pos.add(to.norm().mul(step)), e.R, true)
		} else {
			e.Pos = w.solids.Collide(e.Pos.sub(to.norm().mul(step)), e.R, true)
		}
	}
	e.timer = math.Max(0, e.timer-dt)
}

// stepGiant lumbers toward the nearest player and slams the ground around
// itself.
func (w *World) stepGiant(e *enemy, dt float64) {
	if e.state == "wind" {
		return
	}
	alive := w.alivePlayers()
	if len(alive) == 0 {
		return
	}
	near := nearestPlayer(alive, e.Pos)
	to := near.Pos.sub(e.Pos)
	if e.timer <= 0 && to.len() <= giantRange {
		e.Face = to.norm()
		w.tele(e, &telegraph{
			Kind: "circle", X: e.Pos.X, Y: e.Pos.Y,
			R: giantSlamR, Total: giantWindup, mult: 1.5,
		})
		return
	}
	if e.state == "idle" {
		e.Face = to.norm()
		e.Pos = w.solids.Collide(e.Pos.add(e.Face.mul(giantSpeed*dt)), e.R, e.Flying)
	}
	e.timer = math.Max(0, e.timer-dt)
}
