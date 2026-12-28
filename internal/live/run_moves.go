package live

import "math"

// The Grimm's signature moves. Each one is a telegraph the player can read
// and leave, sometimes followed by a second beat. Damage is a multiple of
// the Grimm's own, like every telegraph's.

const deg = math.Pi / 180

func (v vec) rotate(a float64) vec {
	s, c := math.Sincos(a)
	return vec{v.X*c - v.Y*s, v.X*s + v.Y*c}
}

// aim turns a Grimm to a point and returns the direction, never zero.
func (e *enemy) aim(at vec) vec {
	d := at.sub(e.Pos).norm()
	if d.len() < 0.01 {
		d = vec{0, 1}
	}
	e.Face = d
	return d
}

// useSignature starts a Grimm's signature move when its pause is over and
// the nearest player is in range.
func (w *World) useSignature(e *enemy) bool {
	m := e.move
	if m == nil || e.moveCD > 0 || e.timer > 0 || e.state != "idle" {
		return false
	}
	alive := w.alivePlayers()
	if len(alive) == 0 {
		return false
	}
	near := nearestPlayer(alive, e.Pos)
	if d := near.Pos.dist(e.Pos); d < m.near || d > m.far || !m.use(w, e, near) {
		return false
	}
	e.moveCD = m.every
	if e.Elite {
		e.moveCD *= eliteHaste
	}
	return true
}

// stepCharge carries a Grimm through a lunge, a leap or a rush. A negative
// clock is the wind-up before it leaves the ground.
func (w *World) stepCharge(e *enemy, dt float64) {
	m := e.charge
	if m.t < 0 {
		m.t += dt
		return
	}
	e.Pos = w.solids.Collide(e.Pos.add(m.dir.mul(m.dist/m.total*dt)), e.R, e.airborne())
	if m.dmg > 0 {
		for _, p := range w.alivePlayers() {
			if !m.hits[p.ID] && p.Pos.dist(e.Pos) <= e.R+playerRadius {
				m.hits[p.ID] = true
				w.hurtPlayer(p, m.dmg)
			}
		}
	}
	m.t += dt
	if m.t >= m.total {
		e.charge = nil
	}
}

// leap jumps to a point and lands on whoever is still there.
func (w *World) leap(e *enemy, to vec, radius, windup, mult float64, after func()) {
	d := e.aim(to)
	t := &telegraph{Kind: "circle", X: to.X, Y: to.Y, R: radius, Total: windup, mult: mult, after: after}
	w.tele(e, t)
	e.charge = &motion{dir: d, t: leapTime - t.Total, total: leapTime, dist: to.dist(e.Pos), air: true}
}

// rush warns with a line, then runs through it and hurts whoever it touches.
func (w *World) rush(e *enemy, to vec, length, windup, time, mult float64) {
	d := e.aim(to)
	w.tele(e, &telegraph{
		Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y, R: length, W: e.R * 2, Total: windup,
		after: func() {
			e.charge = &motion{dir: d, total: time, dist: length, dmg: e.damage * mult, hits: map[int]bool{}}
		},
	})
}

// shoot fires one hostile projectile; r is its size, 0 for a plain shot.
func (w *World) shoot(e *enemy, d vec, speed, mult, r float64) {
	w.projs = append(w.projs, &projectile{
		ID: w.id(), Owner: e.ID, Pos: e.Pos.add(d.mul(e.R + 4)), Vel: d.mul(speed),
		Life: hostileProjLife, Dmg: e.damage * mult, R: r, Hostile: true,
	})
}

func useLeap(w *World, e *enemy, p *player) bool {
	w.leap(e, p.Pos, 62, 0.8, 1.2, nil)
	return true
}

func usePounces(w *World, e *enemy, p *player) bool {
	w.leap(e, p.Pos, 50, 0.7, 0.8, func() {
		if p.down <= 0 {
			w.leap(e, p.Pos, 50, 0.6, 0.8, nil)
		}
	})
	return true
}

func useRoll(w *World, e *enemy, p *player) bool {
	w.rush(e, p.Pos, 440, 0.8, 0.65, 1.1)
	return true
}

func useSwoop(w *World, e *enemy, p *player) bool {
	w.rush(e, p.Pos, p.Pos.dist(e.Pos)+140, 0.7, 0.45, 1)
	return true
}

func useFeathers(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	w.tele(e, &telegraph{
		Kind: "cone", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y, R: 240, Arc: 64 * deg, Total: 0.75,
		after: func() {
			for i := -2; i <= 2; i++ {
				w.shoot(e, d.rotate(float64(i)*15*deg), 300, 0.6, 0)
			}
		},
	})
	return true
}

// useSpawn calls a Creep out of the ground, two at most per Wyvern.
func useSpawn(w *World, e *enemy, p *player) bool {
	if w.summon == nil {
		return false
	}
	n := 0
	for _, o := range w.liveEnemies() {
		if o.caller == e.ID {
			n++
		}
	}
	if n >= maxSpawned {
		return false
	}
	at := w.solids.Collide(e.Pos.add(e.aim(p.Pos).mul(e.R+50)), 20, false)
	w.tele(e, &telegraph{
		Kind: "circle", X: at.X, Y: at.Y, R: 34, Total: 1, mult: 0.6,
		after: func() { w.summon(e, at) },
	})
	return true
}

func useRock(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	w.tele(e, &telegraph{
		Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y, R: 420, W: 52, Total: 0.8,
		after: func() { w.shoot(e, d, 230, 1.3, 20) },
	})
	return true
}

func useArms(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	for _, a := range [2]float64{-16 * deg, 16 * deg} {
		v := d.rotate(a)
		w.tele(e, &telegraph{Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: v.X, DY: v.Y, R: 280, W: 44, Total: 0.8, mult: 1.1})
	}
	return true
}

func useStingers(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	for i := range 3 {
		v := d.rotate(float64(i-1) * 14 * deg)
		w.tele(e, &telegraph{
			Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: v.X, DY: v.Y, R: 380, W: 24, Total: 0.6 + 0.2*float64(i),
			after: func() { w.shoot(e, v, 380, 0.75, 0) },
		})
	}
	return true
}

func useSting(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	w.tele(e, &telegraph{Kind: "line", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y, R: 230, W: 48, Total: 0.7, mult: 1.5})
	return true
}

// useRupture cracks the ground in a row, one blast after the other.
func useRupture(w *World, e *enemy, p *player) bool {
	d := e.aim(p.Pos)
	for i := range 4 {
		c := e.Pos.add(d.mul(e.R + 40 + 78*float64(i)))
		w.tele(e, &telegraph{Kind: "circle", X: c.X, Y: c.Y, R: 42, Total: 0.65 + 0.18*float64(i), mult: 1.1})
	}
	return true
}

// useBurst blows the Creep up. Killing or staggering it first stops it.
func useBurst(w *World, e *enemy, _ *player) bool {
	w.tele(e, &telegraph{
		Kind: "circle", X: e.Pos.X, Y: e.Pos.Y, R: 78, Total: 0.85, mult: 1.3,
		after: func() {
			if w.perish != nil {
				w.perish(e)
			}
		},
	})
	return true
}

func useSwipes(w *World, e *enemy, p *player) bool {
	swipe := func(total float64, after func()) {
		d := e.aim(p.Pos)
		w.tele(e, &telegraph{
			Kind: "cone", X: e.Pos.X, Y: e.Pos.Y, DX: d.X, DY: d.Y, R: 125, Arc: 110 * deg, Total: total, mult: 1.1, after: after,
		})
	}
	swipe(0.7, func() { swipe(0.55, nil) })
	return true
}

// useBurrow goes under, out of reach, and comes up where the player stood.
func useBurrow(w *World, e *enemy, p *player) bool {
	at := p.Pos
	e.aim(at)
	e.under = true
	w.tele(e, &telegraph{
		Kind: "circle", X: at.X, Y: at.Y, R: 58, Total: 1, mult: 1.3,
		after: func() {
			e.under = false
			e.Pos = w.solids.Collide(at, e.R, e.Flying)
		},
	})
	return true
}

// useScream barely hurts, but tears half the aura off whoever hears it.
func useScream(w *World, e *enemy, _ *player) bool {
	w.tele(e, &telegraph{Kind: "circle", X: e.Pos.X, Y: e.Pos.Y, R: 165, Total: 1.2, mult: 0.4, drain: 0.5})
	return true
}

// useRing closes in on the player: the ground around first, then the middle.
func useRing(w *World, e *enemy, p *player) bool {
	c := p.Pos
	e.aim(c)
	w.tele(e, &telegraph{
		Kind: "ring", X: c.X, Y: c.Y, R: 62, R2: 150, Total: 0.9, mult: 0.9,
		after: func() {
			w.tele(e, &telegraph{Kind: "circle", X: c.X, Y: c.Y, R: 62, Total: 0.7, mult: 1.1})
		},
	})
	return true
}

func usePound(w *World, e *enemy, p *player) bool {
	c := p.Pos
	w.leap(e, c, 92, 0.95, 1.4, func() {
		w.tele(e, &telegraph{Kind: "ring", X: c.X, Y: c.Y, R: 92, R2: 200, Total: 0.65, mult: 0.8})
	})
	return true
}
