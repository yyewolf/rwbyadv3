package dungeons

import (
	"math/rand"
	"sort"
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
	Seed int64
	// Version is the generator version that built the floor; a run's rooms
	// roll the loot of that version.
	Version int
	Rooms   []*FloorRoom
	Boss    int
	Secret  int // -1 when none
	Dust    int // the dust mine's room, -1 when none
}

// dirDelta holds the grid step per Dir: 0 N, 1 E, 2 S, 3 W.
var dirDelta = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// opposite returns the direction facing back.
func opposite(d Dir) Dir { return Dir((int(d) + 2) % 4) }

// The floor generator's version. Version 1 is the layout the game shipped
// with; version 2 adds the rare dust mine pass; version 3 draws from the
// rooms added since and avoids showing a template twice on one floor;
// version 4 keeps version 3's layouts and rolls room loot from lootkit
// tables. A run stores the version
// that built its floor, so a rebuild mid-run always draws what the player
// saw when the run started.
const FloorVersion = 4

// DustRoomChance is how often a version 2 floor hides a dust mine.
const DustRoomChance = 0.10

// DustDoubleChance is the chance a mine's crystal is worth two instead of
// one, rolled from the room's loot seed.
const DustDoubleChance = 0.25

// dustSeed seeds the mine pass's own generator, kept apart from the layout's
// rng: adding the pass changed no floor without a mine.
const dustSeed int64 = 0xd0575eed

// Generate builds a floor from a seed at version 1: 8–12 rooms laid out by
// an Isaac-style random walk, a boss in the deepest dead end, a treasure and
// an Ambrosius room, the rest fight rooms, and a secret room on about half
// the floors. The same seed always yields the same floor, and no version
// change ever moves a room.
func Generate(seed int64) *Floor {
	return GenerateVersion(seed, 1)
}

// GenerateVersion builds the floor of seed as a run of floor version saw it:
// the layout of Generate, plus the post passes later versions add.
func GenerateVersion(seed int64, version int) *Floor {
	version = max(version, 1) // a run saved without a version is a first one
	rng := rand.New(rand.NewSource(seed))
	var f *Floor
	for try := 0; try < 16; try++ {
		if f = buildFloor(rng, false, version); f != nil {
			break
		}
	}
	// The Isaac walk keeps the room graph a tree, so a dead end to host the
	// boss always exists; this last pass falls back to the deepest room.
	if f == nil {
		f = buildFloor(rng, true, version)
	}
	if f == nil {
		return nil
	}
	f.Seed = seed
	f.Version = version
	if version >= 2 {
		addDustMine(f, version)
	}
	return f
}

// addDustMine is the post pass of version 2 and up: on one floor in ten it turns a
// fight room into a dust mine, keeping the room's seed and position so its
// Grimm and loot redraw exactly as before the swap. A dead end is preferred,
// so the mine feels tucked away; a floor whose dead ends are all taken by
// the boss and the special rooms falls back to any other fight room, so the
// mine keeps its one in ten rate. The roll uses its own generator, so the
// layout's rolls are untouched.
func addDustMine(f *Floor, version int) {
	rng := rand.New(rand.NewSource(f.Seed ^ dustSeed))
	if rng.Float64() >= DustRoomChance {
		return
	}
	var deadEnds, others []int
	for i, r := range f.Rooms {
		if i == 0 || i == f.Boss || r.Role != RoleFight {
			continue
		}
		doors := 0
		for _, d := range r.Doors {
			if d {
				doors++
			}
		}
		if doors == 1 {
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
	templates := RoomsFor(RoleDust, version)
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

func buildFloor(rng *rand.Rand, forceBoss bool, version int) *Floor {
	cells := layout(rng, 8+rng.Intn(5))
	if cells == nil {
		return nil
	}
	f := &Floor{Secret: -1, Dust: -1}
	rooms := make([]*FloorRoom, 0, len(cells))
	for p := range cells {
		rooms = append(rooms, &FloorRoom{Pos: p})
	}
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].Pos.X != rooms[j].Pos.X {
			return rooms[i].Pos.X < rooms[j].Pos.X
		}
		return rooms[i].Pos.Y < rooms[j].Pos.Y
	})
	for i, r := range rooms {
		if r.Pos == (Pos{}) {
			rooms[0], rooms[i] = rooms[i], rooms[0]
			break
		}
	}
	f.Rooms = rooms
	for i, r := range f.Rooms {
		r.Index = i
	}
	byCell := make(map[Pos]*FloorRoom, len(rooms))
	for _, r := range f.Rooms {
		byCell[r.Pos] = r
	}
	f.Rooms[0].Role = RoleStart

	// Doors between every pair of adjacent rooms; the secret room is placed
	// later in an empty cell and never gets one.
	for _, r := range f.Rooms {
		for d := Dir(0); d < 4; d++ {
			n := byCell[Pos{r.Pos.X + dirDelta[d][0], r.Pos.Y + dirDelta[d][1]}]
			if n != nil {
				r.Doors[d] = true
				n.Doors[opposite(d)] = true
			}
		}
	}

	// Depth: BFS distance from the start through doors.
	seen := map[int]bool{0: true}
	for queue := []int{0}; len(queue) > 0; {
		i := queue[0]
		queue = queue[1:]
		for d := Dir(0); d < 4; d++ {
			n := f.Neighbor(i, d)
			if n != nil && !seen[n.Index] {
				n.Depth = f.Rooms[i].Depth + 1
				seen[n.Index] = true
				queue = append(queue, n.Index)
			}
		}
	}

	doors := func(r *FloorRoom) int {
		n := 0
		for _, d := range r.Doors {
			if d {
				n++
			}
		}
		return n
	}

	// Boss: the deepest dead end that is not the start (ties: lowest index).
	boss, best := -1, -1
	for i, r := range f.Rooms {
		if i == 0 || doors(r) != 1 || r.Depth <= best {
			continue
		}
		boss, best = i, r.Depth
	}
	if boss < 0 && !forceBoss {
		return nil
	}
	if boss < 0 {
		for i := 1; i < len(f.Rooms); i++ {
			if f.Rooms[i].Depth > best {
				boss, best = i, f.Rooms[i].Depth
			}
		}
	}
	f.Boss = boss
	f.Rooms[boss].Role = RoleBoss

	// Treasure and Ambrosius: other dead ends first, else a random free room.
	for _, role := range []Role{RoleTreasure, RoleAmbrosius} {
		var cands []int
		for i, r := range f.Rooms {
			if i != 0 && i != f.Boss && r.Role == "" && doors(r) == 1 {
				cands = append(cands, i)
			}
		}
		if len(cands) == 0 {
			for i, r := range f.Rooms {
				if i != 0 && i != f.Boss && r.Role == "" {
					cands = append(cands, i)
				}
			}
		}
		if len(cands) == 0 {
			return nil
		}
		f.Rooms[cands[rng.Intn(len(cands))]].Role = role
	}
	for _, r := range f.Rooms {
		if r.Role == "" {
			r.Role = RoleFight
		}
	}

	// Secret room on about half the floors: an empty cell next to at least
	// two rooms, none of them the boss. Its neighbours get cracked walls
	// toward it; it gets no door.
	if rng.Float64() < 0.5 {
		var spots []Pos
		var arounds [][]int
		visited := map[Pos]bool{}
		for _, r := range f.Rooms {
			for _, dd := range dirDelta {
				p := Pos{r.Pos.X + dd[0], r.Pos.Y + dd[1]}
				if byCell[p] != nil || visited[p] {
					continue
				}
				visited[p] = true
				var around []int
				bossAdj := false
				for _, d2 := range dirDelta {
					n := byCell[Pos{p.X + d2[0], p.Y + d2[1]}]
					if n == nil {
						continue
					}
					around = append(around, n.Index)
					if n.Index == f.Boss {
						bossAdj = true
					}
				}
				if len(around) >= 2 && !bossAdj {
					spots = append(spots, p)
					arounds = append(arounds, around)
				}
			}
		}
		if len(spots) > 0 {
			s := rng.Intn(len(spots))
			secret := &FloorRoom{Index: len(f.Rooms), Pos: spots[s], Role: RoleSecret}
			f.Rooms = append(f.Rooms, secret)
			f.Secret = secret.Index
			for _, i := range arounds[s] {
				r := f.Rooms[i]
				for d := Dir(0); d < 4; d++ {
					if (Pos{r.Pos.X + dirDelta[d][0], r.Pos.Y + dirDelta[d][1]}) == spots[s] {
						r.Cracked[d] = true
					}
				}
			}
		}
	}

	// Templates: fight rooms by depth (farther = harder), everything else
	// from its role's list. Version 3 prefers templates the floor has not
	// used yet.
	used := map[*Room]bool{}
	fresh := func(list []*Room) []*Room {
		if version < 3 {
			return list
		}
		var out []*Room
		for _, tmpl := range list {
			if !used[tmpl] {
				out = append(out, tmpl)
			}
		}
		if len(out) == 0 {
			return list
		}
		return out
	}
	for _, r := range f.Rooms {
		if r.Role == RoleFight {
			minDiff, maxDiff := 1, min(3, 1+r.Depth/2)
			if version >= 3 {
				// The boss sits about four rooms deep: ramp faster and
				// leave the easy rooms behind, or the hard ones never show.
				maxDiff = min(3, r.Depth)
				minDiff = max(1, maxDiff-1)
			}
			var cands []*Room
			for _, tmpl := range RoomsFor(RoleFight, version) {
				if tmpl.Difficulty >= minDiff && tmpl.Difficulty <= maxDiff {
					cands = append(cands, tmpl)
				}
			}
			cands = fresh(cands)
			r.Template = cands[rng.Intn(len(cands))]
			used[r.Template] = true
			continue
		}
		list := RoomsFor(r.Role, version)
		r.Template = list[rng.Intn(len(list))]
	}

	// Per-room seeds for enemies and loot.
	for _, r := range f.Rooms {
		r.Seed = rng.Int63()
	}
	return f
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
	r := f.Rooms[i]
	return f.At(Pos{r.Pos.X + dirDelta[d][0], r.Pos.Y + dirDelta[d][1]})
}
