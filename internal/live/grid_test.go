package live

import (
	"math"
	"testing"
)

func TestGridCollideWall(t *testing.T) {
	g := NewGrid(5, 5)
	g.Set(2, 2, TileWall)

	// A circle walking into the wall tile's left edge from the floor tile
	// beside it ends tangent to that edge.
	p := g.Collide(vec{120, 160}, 12, false)
	if math.Abs(p.X-(2*TileSize-12)) > 0.5 || math.Abs(p.Y-160) > 0.5 {
		t.Errorf("collide left the circle at %v, want tangent to the wall edge at x=%.0f", p, 2*TileSize)
	}

	// From above, tangent to the wall's top edge.
	p = g.Collide(vec{160, 120}, 12, false)
	if math.Abs(p.X-160) > 0.5 || math.Abs(p.Y-(2*TileSize-12)) > 0.5 {
		t.Errorf("collide left the circle at %v, want tangent to the wall edge at y=%.0f", p, 2*TileSize)
	}
}

func TestGridPitBlocksWalkersNotFlyers(t *testing.T) {
	g := NewGrid(4, 4)
	g.Set(2, 2, TilePit)

	// A walker overlapping the pit is pushed back onto the floor.
	p := g.Collide(vec{120, 160}, 12, false)
	if math.Abs(p.X-(2*TileSize-12)) > 0.5 || math.Abs(p.Y-160) > 0.5 {
		t.Errorf("the walker was not pushed out of the pit: %v", p)
	}

	// A flyer crosses the same pit untouched.
	q := g.Collide(vec{160, 160}, 12, true)
	if q.X != 160 || q.Y != 160 {
		t.Errorf("the flyer was moved while over the pit: %v", q)
	}
}

func TestGridLockedDoorIsSolid(t *testing.T) {
	g := NewGrid(3, 3)
	g.Set(1, 1, TileDoor)

	g.Locked = true
	if !g.solid(TileDoor, false) {
		t.Error("a locked door is not solid")
	}
	p := g.Collide(vec{136, 96}, 12, false)
	if math.Abs(p.X-(2*TileSize+12)) > 0.5 || math.Abs(p.Y-96) > 0.5 {
		t.Errorf("the walker crossed the locked door: %v", p)
	}

	g.Locked = false
	if g.solid(TileDoor, false) {
		t.Error("an unlocked door is solid")
	}
	q := g.Collide(vec{136, 96}, 12, false)
	if q.X != 136 || q.Y != 96 {
		t.Errorf("the walker was stopped by the open door: %v", q)
	}
}

func TestGridBlocksShots(t *testing.T) {
	g := NewGrid(4, 4)
	if g.Blocks(vec{80, 80}) {
		t.Error("a floor tile blocked a shot")
	}
	g.Set(2, 2, TilePit)
	if g.Blocks(vec{160, 160}) {
		t.Error("a pit blocked a shot")
	}
	g.Set(2, 2, TilePillar)
	if !g.Blocks(vec{160, 160}) {
		t.Error("a pillar did not block a shot")
	}
	g.Set(2, 2, TileWall)
	if !g.Blocks(vec{160, 160}) {
		t.Error("a wall did not block a shot")
	}
	g.Set(2, 2, TileCracked)
	if !g.Blocks(vec{160, 160}) {
		t.Error("a cracked wall did not block a shot")
	}
	g.Set(2, 2, TileDoor)
	g.Locked = true
	if !g.Blocks(vec{160, 160}) {
		t.Error("a locked door did not block a shot")
	}
	g.Locked = false
	if g.Blocks(vec{160, 160}) {
		t.Error("an open door blocked a shot")
	}
	if !g.Blocks(vec{-10, 200}) {
		t.Error("a shot outside the grid was not stopped")
	}
}

func TestGridCornerNoTunnel(t *testing.T) {
	g := NewGrid(8, 8)
	// A 2×2 block of walls in the middle: the circle marches straight
	// into its corner.
	for _, c := range [][2]int{{4, 4}, {5, 4}, {4, 5}, {5, 5}} {
		g.Set(c[0], c[1], TileWall)
	}

	p := vec{240, 240}
	step := vec{20 / math.Sqrt2, 20 / math.Sqrt2}
	for i := 0; i < 100; i++ {
		p = g.Collide(p.add(step), 12, false)
		for ty := 0; ty < 8; ty++ {
			for tx := 0; tx < 8; tx++ {
				if !g.solid(g.At(tx, ty), false) {
					continue
				}
				cx := math.Max(float64(tx)*TileSize, math.Min(p.X, float64(tx+1)*TileSize))
				cy := math.Max(float64(ty)*TileSize, math.Min(p.Y, float64(ty+1)*TileSize))
				if d := math.Hypot(p.X-cx, p.Y-cy); d < 12-0.5 {
					t.Fatalf("after %d steps the circle at %v sits inside the wall tile (%d,%d)", i+1, p, tx, ty)
				}
			}
		}
	}
}

// TestGridCollideLeavesWalls puts a circle's centre on every spot of a
// walled room, walls included: wherever a shove leaves it, Collide brings it
// back onto the floor. A corner tile used to pass it between its two
// neighbours forever.
func TestGridCollideLeavesWalls(t *testing.T) {
	g := NewGrid(6, 5)
	for y := range g.H {
		for x := range g.W {
			if x == 0 || y == 0 || x == g.W-1 || y == g.H-1 {
				g.Set(x, y, TileWall)
			}
		}
	}
	g.Set(2, 2, TilePillar)
	w, h := g.Size()
	for _, r := range []float64{playerRadius, 30} {
		for y := 1.0; y < h; y += 7 {
			for x := 1.0; x < w; x += 7 {
				p := g.Collide(vec{x, y}, r, false)
				if tile := g.At(g.TileAt(p)); g.solid(tile, false) {
					t.Fatalf("a circle of radius %g at (%g,%g) ended inside tile %v at %v", r, x, y, tile, p)
				}
			}
		}
	}
}
