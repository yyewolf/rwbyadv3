package dungeons

import (
	"cmp"
	"math/rand"
	"slices"
)

// Pos is a room coordinate on the floor grid.
type Pos struct{ X, Y int }

// FloorRoom is one room of a generated floor.
type FloorRoom struct {
	Index    int
	Pos      Pos
	Role     Role
	Template *Room
	Doors    [4]bool // a visible door toward that direction
	Cracked  [4]bool // a cracked wall toward the secret room
	Depth    int     // BFS distance from the start through doors
	Seed     int64   // per-room seed for enemies and loot
}

// Floor is a generated dungeon floor; Rooms[0] is the start room.
type Floor struct {
	Seed   int64
	Rooms  []*FloorRoom
	Boss   int
	Secret int // -1 when none
	Dust   int // the dust mine's room, -1 when none
}

// dirDelta holds the grid step per Dir: 0 N, 1 E, 2 S, 3 W.
var dirDelta = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// step is the position next to p toward d.
func (p Pos) step(d Dir) Pos { return Pos{p.X + dirDelta[d][0], p.Y + dirDelta[d][1]} }

// deadEnd reports whether the room has a single door.
func (r *FloorRoom) deadEnd() bool {
	doors := 0
	for _, open := range r.Doors {
		if open {
			doors++
		}
	}
	return doors == 1
}

// opposite returns the direction facing back.
func opposite(d Dir) Dir { return Dir((int(d) + 2) % 4) }

// FloorVersion is the floor generator's version, recorded on every run.
// Versions 1 and 2 are sunset: every stored version builds today's floor,
// with the dust mine pass and templates kept fresh across a floor. The
// stored version stays as the hook for a compatibility layer, should one be
// needed after v2.0.0; until then a layout change moves runs in progress.
const FloorVersion = 3

// DustRoomChance is how often a floor hides a dust mine.
const DustRoomChance = 0.10

// DustDoubleChance is the chance a mine's crystal is worth two instead of
// one, rolled from the room's loot seed.
const DustDoubleChance = 0.25

// dustSeed seeds the mine pass's own generator, kept apart from the layout's
// rng: adding the pass changed no floor without a mine.
const dustSeed int64 = 0xd0575eed

// Generate builds a floor from a seed: 8–12 rooms laid out by an
// Isaac-style random walk, a boss in the deepest dead end, a treasure and
// an Ambrosius room, the rest fight rooms, a secret room on about half the
// floors and a dust mine on one in ten. The same seed always yields the
// same floor.
func Generate(seed int64) *Floor {
	return GenerateVersion(seed, FloorVersion)
}

// GenerateVersion builds the floor of seed for a run that stored version.
// Every version builds today's floor (see FloorVersion); the parameter is
// where a compatibility layer would branch.
func GenerateVersion(seed int64, version int) *Floor {
	rng := rand.New(rand.NewSource(seed))
	var f *Floor
	for try := 0; try < 16; try++ {
		if f = buildFloor(rng, false); f != nil {
			break
		}
	}
	// The Isaac walk keeps the room graph a tree, so a dead end to host the
	// boss always exists; this last pass falls back to the deepest room.
	if f == nil {
		f = buildFloor(rng, true)
	}
	if f == nil {
		return nil
	}
	f.Seed = seed
	addDustMine(f)
	return f
}

// addDustMine is the post pass that, on one floor in ten, turns a
// fight room into a dust mine, keeping the room's seed and position so its
// Grimm and loot redraw exactly as before the swap. A dead end is preferred,
// so the mine feels tucked away; a floor whose dead ends are all taken by
// the boss and the special rooms falls back to any other fight room, so the
// mine keeps its one in ten rate. The roll uses its own generator, so the
// layout's rolls are untouched.
func addDustMine(f *Floor) {
	rng := rand.New(rand.NewSource(f.Seed ^ dustSeed))
	if rng.Float64() >= DustRoomChance {
		return
	}
	var deadEnds, others []int
	for i, r := range f.Rooms {
		if i == 0 || i == f.Boss || r.Role != RoleFight {
			continue
		}
		if r.deadEnd() {
			deadEnds = append(deadEnds, i)
		} else {
			others = append(others, i)
		}
	}
	cands := deadEnds
	if len(cands) == 0 {
		cands = others
	}
	if len(cands) == 0 {
		return
	}
	r := f.Rooms[cands[rng.Intn(len(cands))]]
	r.Role = RoleDust
	templates := RoomsFor(RoleDust)
	r.Template = templates[rng.Intn(len(templates))]
	f.Dust = r.Index
}

// layout grows n rooms out of (0,0): each new cell touches at most one
// existing room (the Isaac rule), which keeps the room graph a tree. It
// returns nil when the attempt budget runs out before n rooms exist.
func layout(rng *rand.Rand, n int) map[Pos]bool {
	cells := map[Pos]bool{{0, 0}: true}
	order := make([]Pos, 1, n)
	order[0] = Pos{0, 0}
	for tries := 0; len(cells) < n && tries < 200*n; tries++ {
		from := order[rng.Intn(len(order))]
		d := dirDelta[rng.Intn(4)]
		p := Pos{from.X + d[0], from.Y + d[1]}
		if cells[p] {
			continue
		}
		touch := 0
		for _, d2 := range dirDelta {
			if cells[Pos{p.X + d2[0], p.Y + d2[1]}] {
				touch++
			}
		}
		if touch > 1 {
			continue
		}
		cells[p] = true
		order = append(order, p)
	}
	if len(cells) < n {
		return nil
	}
	return cells
}

// buildFloor lays a floor out, or returns nil when the walk or the roles do
// not fit. Every step draws from the one rng, so their order is part of what a
// seed means: moving one changes every floor.
func buildFloor(rng *rand.Rand, forceBoss bool) *Floor {
	cells := layout(rng, 8+rng.Intn(5))
	if cells == nil {
		return nil
	}
	f := &Floor{Rooms: placeRooms(cells), Secret: -1, Dust: -1}
	f.openDoors()
	f.measureDepth()
	if !f.placeBoss(forceBoss) || !f.placeSpecials(rng) {
		return nil
	}
	f.placeSecret(rng)
	f.pickTemplates(rng)

	// Per-room seeds for enemies and loot.
	for _, r := range f.Rooms {
		r.Seed = rng.Int63()
	}
	return f
}

// placeRooms turns the walk's cells into rooms, by column then row, with the
// start room swapped to the front.
func placeRooms(cells map[Pos]bool) []*FloorRoom {
	rooms := make([]*FloorRoom, 0, len(cells))
	for p := range cells {
		rooms = append(rooms, &FloorRoom{Pos: p})
	}
	slices.SortFunc(rooms, func(a, b *FloorRoom) int {
		return cmp.Or(cmp.Compare(a.Pos.X, b.Pos.X), cmp.Compare(a.Pos.Y, b.Pos.Y))
	})
	start := slices.IndexFunc(rooms, func(r *FloorRoom) bool { return r.Pos == Pos{} })
	rooms[0], rooms[start] = rooms[start], rooms[0]
	rooms[0].Role = RoleStart
	for i, r := range rooms {
		r.Index = i
	}
	return rooms
}

// openDoors puts a door between every pair of adjacent rooms. The secret room
// is placed later and never gets one.
func (f *Floor) openDoors() {
	for _, r := range f.Rooms {
		for d := range Dir(4) {
			r.Doors[d] = f.At(r.Pos.step(d)) != nil
		}
	}
}

// measureDepth sets every room's distance from the start through doors, breadth
// first.
func (f *Floor) measureDepth() {
	seen := map[int]bool{0: true}
	for queue := []int{0}; len(queue) > 0; queue = queue[1:] {
		i := queue[0]
		for d := range Dir(4) {
			n := f.Neighbor(i, d)
			if n != nil && !seen[n.Index] {
				n.Depth = f.Rooms[i].Depth + 1
				seen[n.Index] = true
				queue = append(queue, n.Index)
			}
		}
	}
}

// placeBoss puts the boss in the deepest dead end that is not the start, the
// first of equals. It reports whether there is one; with force, the deepest
// room of any kind does.
func (f *Floor) placeBoss(force bool) bool {
	deepest := func(fits func(*FloorRoom) bool) *FloorRoom {
		var best *FloorRoom
		for _, r := range f.Rooms[1:] {
			if fits(r) && (best == nil || r.Depth > best.Depth) {
				best = r
			}
		}
		return best
	}

	boss := deepest((*FloorRoom).deadEnd)
	if boss == nil && force {
		boss = deepest(func(*FloorRoom) bool { return true })
	}
	if boss == nil {
		return false
	}
	boss.Role = RoleBoss
	f.Boss = boss.Index
	return true
}

// placeSpecials puts the treasure and Ambrosius in the other dead ends, else in
// any free room, and makes the rest fights. It reports whether both fit.
func (f *Floor) placeSpecials(rng *rand.Rand) bool {
	for _, role := range []Role{RoleTreasure, RoleAmbrosius} {
		var deadEnds, free []*FloorRoom
		for _, r := range f.Rooms {
			if r.Role != "" {
				continue
			}
			free = append(free, r)
			if r.deadEnd() {
				deadEnds = append(deadEnds, r)
			}
		}
		cands := deadEnds
		if len(cands) == 0 {
			cands = free
		}
		if len(cands) == 0 {
			return false
		}
		cands[rng.Intn(len(cands))].Role = role
	}
	for _, r := range f.Rooms {
		if r.Role == "" {
			r.Role = RoleFight
		}
	}
	return true
}

// placeSecret hides a secret room on about half the floors: in an empty cell
// next to at least two rooms, none of them the boss. Its neighbours get cracked
// walls toward it; it gets no door.
func (f *Floor) placeSecret(rng *rand.Rand) {
	if rng.Float64() >= 0.5 {
		return
	}

	var spots []Pos
	visited := map[Pos]bool{}
	for _, r := range f.Rooms {
		for d := range Dir(4) {
			p := r.Pos.step(d)
			if visited[p] || f.At(p) != nil {
				continue
			}
			visited[p] = true
			if f.hidesSecret(p) {
				spots = append(spots, p)
			}
		}
	}
	if len(spots) == 0 {
		return
	}

	secret := &FloorRoom{Index: len(f.Rooms), Pos: spots[rng.Intn(len(spots))], Role: RoleSecret}
	f.Rooms = append(f.Rooms, secret)
	f.Secret = secret.Index
	for d := range Dir(4) {
		if n := f.Neighbor(secret.Index, d); n != nil {
			n.Cracked[opposite(d)] = true
		}
	}
}

// hidesSecret reports whether the empty cell p can hold the secret room.
func (f *Floor) hidesSecret(p Pos) bool {
	around := 0
	for d := range Dir(4) {
		n := f.At(p.step(d))
		if n == nil {
			continue
		}
		if n.Index == f.Boss {
			return false
		}
		around++
	}
	return around >= 2
}

// pickTemplates draws every room's template: fight rooms by depth, farther is
// harder, preferring templates the floor has not used yet, and the others from
// their role's list.
func (f *Floor) pickTemplates(rng *rand.Rand) {
	used := map[*Room]bool{}
	for _, r := range f.Rooms {
		cands := RoomsFor(r.Role)
		if r.Role == RoleFight {
			cands = fightTemplates(cands, r.Depth, used)
		}
		r.Template = cands[rng.Intn(len(cands))]
		used[r.Template] = true
	}
}

// fightTemplates is the templates hard enough for a depth that are not used
// yet, or all of them once every one is.
func fightTemplates(all []*Room, depth int, used map[*Room]bool) []*Room {
	// The boss sits about four rooms deep: ramp fast and leave the easy rooms
	// behind, or the hard ones never show.
	hardest := min(3, depth)
	easiest := max(1, hardest-1)

	var fits, fresh []*Room
	for _, tmpl := range all {
		if tmpl.Difficulty < easiest || tmpl.Difficulty > hardest {
			continue
		}
		fits = append(fits, tmpl)
		if !used[tmpl] {
			fresh = append(fresh, tmpl)
		}
	}
	if len(fresh) == 0 {
		return fits
	}
	return fresh
}

// At returns the room at p, or nil when the floor has none there.
func (f *Floor) At(p Pos) *FloorRoom {
	for _, r := range f.Rooms {
		if r.Pos == p {
			return r
		}
	}
	return nil
}

// Neighbor returns the room adjacent to room i toward d, or nil.
func (f *Floor) Neighbor(i int, d Dir) *FloorRoom {
	return f.At(f.Rooms[i].Pos.step(d))
}
