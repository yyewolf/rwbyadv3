package live

import "math"

type vec struct{ X, Y float64 }

func (a vec) add(b vec) vec      { return vec{a.X + b.X, a.Y + b.Y} }
func (a vec) sub(b vec) vec      { return vec{a.X - b.X, a.Y - b.Y} }
func (a vec) mul(k float64) vec  { return vec{a.X * k, a.Y * k} }
func (a vec) dot(b vec) float64  { return a.X*b.X + a.Y*b.Y }
func (a vec) len() float64       { return math.Hypot(a.X, a.Y) }
func (a vec) dist(b vec) float64 { return a.sub(b).len() }
func (a vec) angleTo(b vec) float64 {
	return math.Abs(math.Remainder(math.Atan2(b.Y, b.X)-math.Atan2(a.Y, a.X), 2*math.Pi))
}
func (a vec) norm() vec {
	l := a.len()
	if l < 1e-9 {
		return vec{}
	}
	return vec{a.X / l, a.Y / l}
}

// finite reports whether every component is a plain number, so a hostile
// input cannot smuggle NaN or ±Inf into the simulation.
func (a vec) finite() bool {
	return !math.IsNaN(a.X) && !math.IsNaN(a.Y) && !math.IsInf(a.X, 0) && !math.IsInf(a.Y, 0)
}

type circle struct {
	Pos vec     `json:"p"`
	R   float64 `json:"r"`
}

var pillars = []circle{
	{vec{250, 190}, 26}, {vec{710, 190}, 26}, {vec{250, 450}, 26}, {vec{710, 450}, 26},
}

func clampToWorld(p vec, r float64) vec {
	p.X = math.Max(wall+r, math.Min(worldW-wall-r, p.X))
	p.Y = math.Max(wall+r, math.Min(worldH-wall-r, p.Y))
	return p
}

func pushOut(p vec, r float64, c circle) vec {
	d := p.sub(c.Pos)
	if l := d.len(); l < r+c.R {
		if l < 1e-6 {
			d, l = vec{0, 1}, 1
		}
		return c.Pos.add(d.mul((r + c.R) / l))
	}
	return p
}
