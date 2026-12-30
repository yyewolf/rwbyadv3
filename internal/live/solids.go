package live

// Solids is a fight's solid geometry: what blocks movement and shots.
// The arena plays on its fixed pillars over the world's walls; the
// dungeon builds a tile grid per room.
type Solids interface {
	// Collide pushes a circle at p with radius r out of everything solid and
	// back inside the world. flying circles ignore pits.
	Collide(p vec, r float64, flying bool) vec
	// Blocks reports whether a shot at p hits something solid.
	Blocks(p vec) bool
	// Confine keeps the boss on the floor. It strides over the arena's
	// pillars, but a dungeon room stops it like any other Grimm.
	Confine(p vec, r float64) vec
	Size() (w, h float64)
}

// arenaFloor is the arena's floor: the four pillars pushed out of, then
// the world clamped — exactly today's collision. Shots stop on the
// pillars and at the walls. Flying changes nothing here: there are no
// pits.
type arenaFloor struct{}

func (arenaFloor) Collide(p vec, r float64, _ bool) vec {
	for _, c := range pillars {
		p = pushOut(p, r, c)
	}
	return clampToWorld(p, r)
}

func (arenaFloor) Blocks(p vec) bool {
	for _, c := range pillars {
		if p.dist(c.Pos) <= c.R {
			return true
		}
	}
	return p.X < wall || p.Y < wall || p.X > worldW-wall || p.Y > worldH-wall
}

func (arenaFloor) Confine(p vec, r float64) vec { return clampToWorld(p, r) }

func (arenaFloor) Size() (w, h float64) { return worldW, worldH }
