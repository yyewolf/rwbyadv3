package live

import "math"

// Tile is one cell of a dungeon room's tile grid.
type Tile byte

const (
	TileFloor Tile = iota
	TileWall
	TilePillar
	TilePit
	TileSpikes
	TileDecor   // drawn, no collision
	TileDoor    // solid while the grid is locked, floor otherwise
	TileCracked // solid until opened (becomes TileDoor)
)

// TileSize is a room tile's edge in world pixels; a 15×9 room is the
// arena canvas's 960×576.
const TileSize = 64.0

// Grid is one room's floor: the Solids the World's combat plays on.
// Tiles are row-major. Locked marks a fight room whose doors are shut
// until its Grimm are dead.
type Grid struct {
	W, H   int
	Tiles  []Tile // row-major, len W*H
	Locked bool
}

var _ Solids = (*Grid)(nil)

// NewGrid returns a w×h grid of floor tiles.
func NewGrid(w, h int) *Grid {
	return &Grid{W: w, H: h, Tiles: make([]Tile, w*h)}
}

// At reads one tile; anything outside the grid is a wall, so nothing
// escapes the room's border.
func (g *Grid) At(tx, ty int) Tile {
	if tx < 0 || ty < 0 || tx >= g.W || ty >= g.H {
		return TileWall
	}
	return g.Tiles[ty*g.W+tx]
}

// Set writes one tile, ignoring out-of-range cells.
func (g *Grid) Set(tx, ty int, t Tile) {
	if tx < 0 || ty < 0 || tx >= g.W || ty >= g.H {
		return
	}
	g.Tiles[ty*g.W+tx] = t
}

// TileAt maps a world position to its tile coordinates.
func (g *Grid) TileAt(p vec) (tx, ty int) {
	return int(math.Floor(p.X / TileSize)), int(math.Floor(p.Y / TileSize))
}

// solid reports whether a tile stops movement: walls, pillars and cracked
// walls always, a door while the room is locked, a pit for anything that
// cannot fly over it. Spikes and decoration are walked on.
func (g *Grid) solid(t Tile, flying bool) bool {
	switch t {
	case TileWall, TilePillar, TileCracked:
		return true
	case TileDoor:
		return g.Locked
	case TilePit:
		return !flying
	}
	return false
}

// Collide pushes a circle out of every solid tile it overlaps — two
// passes, so a push out of one tile cannot leave it inside a neighbour —
// then clamps it inside the room. A centre already inside a solid tile (a
// crowd can shove a player there) first goes back to the nearest open one:
// pushing it out of its own tile would only hand it to the next wall.
func (g *Grid) Collide(p vec, r float64, flying bool) vec {
	if g.solid(g.At(g.TileAt(p)), flying) {
		p = g.nearestOpen(p, flying)
	}
	for pass := 0; pass < 2; pass++ {
		tx0, ty0 := int(math.Floor((p.X-r)/TileSize)), int(math.Floor((p.Y-r)/TileSize))
		tx1, ty1 := int(math.Floor((p.X+r)/TileSize)), int(math.Floor((p.Y+r)/TileSize))
		for ty := ty0; ty <= ty1; ty++ {
			for tx := tx0; tx <= tx1; tx++ {
				if !g.solid(g.At(tx, ty), flying) {
					continue
				}
				p = pushOutOfRect(p, r, float64(tx)*TileSize, float64(ty)*TileSize)
			}
		}
	}
	p.X = math.Max(r, math.Min(float64(g.W)*TileSize-r, p.X))
	p.Y = math.Max(r, math.Min(float64(g.H)*TileSize-r, p.Y))
	return p
}

// nearestOpen is the point closest to p on a tile that is not solid, or p
// itself when the whole grid is.
func (g *Grid) nearestOpen(p vec, flying bool) vec {
	best, bestDist := p, math.Inf(1)
	for ty := range g.H {
		for tx := range g.W {
			if g.solid(g.At(tx, ty), flying) {
				continue
			}
			x, y := float64(tx)*TileSize, float64(ty)*TileSize
			c := vec{math.Max(x, math.Min(p.X, x+TileSize)), math.Max(y, math.Min(p.Y, y+TileSize))}
			if d := c.dist(p); d < bestDist {
				best, bestDist = c, d
			}
		}
	}
	return best
}

// pushOutOfRect pushes a circle of radius r out of the TileSize square
// whose top-left corner is at x, y: away from the square's closest point,
// or out through its nearest edge when the centre is inside. A hair of
// slack keeps a resting circle from wobbling on the exact boundary.
func pushOutOfRect(p vec, r, x, y float64) vec {
	const eps = 0.01
	c := vec{
		math.Max(x, math.Min(p.X, x+TileSize)),
		math.Max(y, math.Min(p.Y, y+TileSize)),
	}
	d := p.sub(c)
	if l := d.len(); l > eps {
		if l < r {
			return c.add(d.mul((r + eps) / l))
		}
		return p
	}
	// The centre is on the square or inside it: leave through the
	// nearest edge.
	left, top := p.X-x, p.Y-y
	right, bottom := x+TileSize-p.X, y+TileSize-p.Y
	switch m := math.Min(math.Min(left, right), math.Min(top, bottom)); m {
	case left:
		return vec{x - r - eps, p.Y}
	case right:
		return vec{x + TileSize + r + eps, p.Y}
	case top:
		return vec{p.X, y - r - eps}
	default:
		return vec{p.X, y + TileSize + r + eps}
	}
}

// Blocks reports whether a shot at p is stopped: walls, pillars, cracked
// walls and locked doors are; pits never stop a shot; outside the grid
// is wall.
func (g *Grid) Blocks(p vec) bool {
	switch t := g.At(g.TileAt(p)); t {
	case TileWall, TilePillar, TileCracked:
		return true
	case TileDoor:
		return g.Locked
	}
	return false
}

// Confine pushes the boss out of everything solid.
func (g *Grid) Confine(p vec, r float64) vec { return g.Collide(p, r, false) }

// Size is the room's world size in pixels.
func (g *Grid) Size() (w, h float64) { return float64(g.W) * TileSize, float64(g.H) * TileSize }
