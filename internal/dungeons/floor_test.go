package dungeons

import (
	"reflect"
	"testing"
)

// step holds the grid step per Dir: 0 N, 1 E, 2 S, 3 W.
var step = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func back(d Dir) Dir { return Dir((int(d) + 2) % 4) }

func doorCount(r *FloorRoom) int {
	n := 0
	for _, d := range r.Doors {
		if d {
			n++
		}
	}
	return n
}

func TestGenerateDeterministic(t *testing.T) {
	a := Generate(12345)
	b := Generate(12345)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed produced different floors")
	}
}

func TestGenerateRoomCount(t *testing.T) {
	for seed := int64(0); seed < 500; seed++ {
		f := Generate(seed)
		if f.Rooms[0].Role != RoleStart {
			t.Fatalf("seed %d: room 0 is a %q room, want start", seed, f.Rooms[0].Role)
		}
		n := len(f.Rooms)
		if f.Secret >= 0 {
			n--
		}
		if n < 8 || n > 12 {
			t.Fatalf("seed %d: %d non-secret rooms, want 8..12", seed, n)
		}
	}
}

func TestGenerateAlwaysHasBoss(t *testing.T) {
	for seed := int64(0); seed < 500; seed++ {
		f := Generate(seed)
		bosses := 0
		for i, r := range f.Rooms {
			if r.Role != RoleBoss {
				continue
			}
			bosses++
			if i == 0 {
				t.Fatalf("seed %d: room 0 is the boss", seed)
			}
			if n := doorCount(r); n != 1 {
				t.Fatalf("seed %d: boss room has %d doors, want exactly 1", seed, n)
			}
		}
		if bosses != 1 {
			t.Fatalf("seed %d: %d boss rooms, want exactly 1", seed, bosses)
		}
		if f.Boss < 0 || f.Boss >= len(f.Rooms) || f.Rooms[f.Boss].Role != RoleBoss {
			t.Fatalf("seed %d: f.Boss=%d does not name the boss room", seed, f.Boss)
		}
	}
}

func TestGenerateSpecialRooms(t *testing.T) {
	for seed := int64(0); seed < 500; seed++ {
		f := Generate(seed)
		var treasure, ambrosius []int
		for i, r := range f.Rooms {
			switch r.Role {
			case RoleTreasure:
				treasure = append(treasure, i)
			case RoleAmbrosius:
				ambrosius = append(ambrosius, i)
			}
		}
		if len(treasure) != 1 {
			t.Fatalf("seed %d: %d treasure rooms, want exactly 1", seed, len(treasure))
		}
		if len(ambrosius) != 1 {
			t.Fatalf("seed %d: %d Ambrosius rooms, want exactly 1", seed, len(ambrosius))
		}
		if treasure[0] == ambrosius[0] {
			t.Fatalf("seed %d: treasure and Ambrosius share a room", seed)
		}
	}
}

func TestGenerateSecret(t *testing.T) {
	const seeds = 500
	present := 0
	for seed := int64(0); seed < seeds; seed++ {
		f := Generate(seed)
		if f.Secret < 0 {
			continue
		}
		present++
		s := f.Rooms[f.Secret]
		if s.Role != RoleSecret {
			t.Fatalf("seed %d: f.Secret names a %q room", seed, s.Role)
		}
		for d := Dir(0); d < 4; d++ {
			if s.Doors[d] {
				t.Fatalf("seed %d: secret room has a door", seed)
			}
		}
		neighbours := 0
		for d := Dir(0); d < 4; d++ {
			n := f.At(Pos{s.Pos.X + step[d][0], s.Pos.Y + step[d][1]})
			if n == nil {
				continue
			}
			neighbours++
			if n.Role == RoleBoss {
				t.Fatalf("seed %d: secret room is next to the boss", seed)
			}
			if !n.Cracked[back(d)] {
				t.Fatalf("seed %d: room %d lacks a cracked wall toward the secret", seed, n.Index)
			}
		}
		if neighbours < 2 {
			t.Fatalf("seed %d: secret room has %d neighbours, want at least 2", seed, neighbours)
		}
	}
	if present*100 < 35*seeds || present*100 > 65*seeds {
		t.Fatalf("secret room on %d of %d floors, want 35..65%%", present, seeds)
	}
}

func TestGenerateDoorsSymmetric(t *testing.T) {
	for seed := int64(0); seed < 200; seed++ {
		f := Generate(seed)
		for i, r := range f.Rooms {
			if r.Role == RoleSecret {
				continue
			}
			for d := Dir(0); d < 4; d++ {
				n := f.Neighbor(i, d)
				if n == nil || n.Role == RoleSecret {
					if r.Doors[d] {
						t.Fatalf("seed %d: room %d has a door toward %d with no room behind", seed, i, d)
					}
					continue
				}
				if r.Doors[d] != n.Doors[back(d)] {
					t.Fatalf("seed %d: doors between rooms %d and %d are asymmetric", seed, i, n.Index)
				}
			}
		}
	}
}

// TestGenerateUnchanged pins the versioned generator: version 1 is exactly
// today's floor, and version 2 is the same floor with at most one fight
// room swapped for a dust room, its seed and position kept.
func TestGenerateUnchanged(t *testing.T) {
	for seed := int64(1); seed <= 500; seed++ {
		base := Generate(seed)
		if base.Dust != -1 {
			t.Fatalf("seed %d: the unversioned floor has a dust room at %d", seed, base.Dust)
		}
		if v1 := GenerateVersion(seed, 1); !reflect.DeepEqual(v1, base) {
			t.Fatalf("seed %d: a version 1 floor differs from Generate", seed)
		}
		v2 := GenerateVersion(seed, 2)
		if len(v2.Rooms) != len(base.Rooms) || v2.Boss != base.Boss || v2.Secret != base.Secret {
			t.Fatalf("seed %d: a version 2 floor changed the floor's shape", seed)
		}
		changed := -1
		for i := range base.Rooms {
			a, b := base.Rooms[i], v2.Rooms[i]
			if a.Pos != b.Pos || a.Seed != b.Seed || a.Doors != b.Doors || a.Cracked != b.Cracked || a.Depth != b.Depth || a.Index != b.Index {
				t.Fatalf("seed %d: room %d changed beyond its role and template", seed, i)
			}
			if a.Role == b.Role && a.Template == b.Template {
				continue
			}
			if changed >= 0 {
				t.Fatalf("seed %d: rooms %d and %d both changed", seed, changed, i)
			}
			changed = i
			if a.Role != RoleFight || b.Role != RoleDust {
				t.Fatalf("seed %d: room %d went %q → %q, want fight → dust", seed, i, a.Role, b.Role)
			}
			if !b.Template.Has(RoleDust) {
				t.Fatalf("seed %d: the dust room uses template %q, want a dust one", seed, b.Template.Name)
			}
		}
		if (v2.Dust >= 0) != (changed >= 0) {
			t.Fatalf("seed %d: f.Dust = %d but the changed room is %d", seed, v2.Dust, changed)
		}
		if v2.Dust >= 0 && v2.Dust != changed {
			t.Fatalf("seed %d: f.Dust = %d, want %d", seed, v2.Dust, changed)
		}
	}
}

// TestDustRoomPlacement checks every mine the version 2 pass can draw: a
// fight room, never the start, boss, treasure, Ambrosius or secret room, and
// a dead end whenever the floor had a dead end fight room to offer.
func TestDustRoomPlacement(t *testing.T) {
	for seed := int64(1); seed <= 500; seed++ {
		f := GenerateVersion(seed, 2)
		if f.Dust < 0 {
			continue
		}
		if f.Dust >= len(f.Rooms) || f.Rooms[f.Dust].Role != RoleDust {
			t.Fatalf("seed %d: f.Dust = %d does not name the dust room", seed, f.Dust)
		}
		r := f.Rooms[f.Dust]
		deadEndFree := false
		for i, b := range Generate(seed).Rooms {
			if i != 0 && b.Role == RoleFight && doorCount(b) == 1 {
				deadEndFree = true
			}
		}
		if n := doorCount(r); deadEndFree && n != 1 {
			t.Fatalf("seed %d: the dust room has %d doors although a dead end was free", seed, n)
		}
		if f.Dust == 0 {
			t.Fatalf("seed %d: the dust room is the start", seed)
		}
		if f.Dust == f.Boss {
			t.Fatalf("seed %d: the dust room is the boss", seed)
		}
		if f.Secret == f.Dust {
			t.Fatalf("seed %d: the dust room is the secret", seed)
		}
		for _, taken := range []Role{RoleStart, RoleBoss, RoleTreasure, RoleAmbrosius, RoleSecret} {
			if r.Template.Has(taken) {
				t.Fatalf("seed %d: the dust room uses a %q template", seed, taken)
			}
		}
	}
}

// TestDustRoomRate pins the mine's rarity: over many seeds, the share of
// version 2 floors with a mine stays near DustRoomChance, one in ten.
func TestDustRoomRate(t *testing.T) {
	const seeds = 10000
	found := 0
	for seed := int64(1); seed <= seeds; seed++ {
		if GenerateVersion(seed, 2).Dust >= 0 {
			found++
		}
	}
	if share := float64(found) / seeds; share < 0.08 || share > 0.12 {
		t.Fatalf("a mine on %d of %d floors (%.1f%%), want 8..12%%", found, seeds, share*100)
	}
}

func TestGenerateConnected(t *testing.T) {
	for seed := int64(0); seed < 200; seed++ {
		f := Generate(seed)
		seen := map[int]bool{0: true}
		for queue := []int{0}; len(queue) > 0; {
			i := queue[0]
			queue = queue[1:]
			for d := Dir(0); d < 4; d++ {
				if !f.Rooms[i].Doors[d] {
					continue
				}
				n := f.Neighbor(i, d)
				if n != nil && !seen[n.Index] {
					seen[n.Index] = true
					queue = append(queue, n.Index)
				}
			}
		}
		for i, r := range f.Rooms {
			if r.Role != RoleSecret && !seen[i] {
				t.Fatalf("seed %d: room %d is unreachable from the start", seed, i)
			}
		}
	}
}

// TestFloorsRepeatLess checks what version 3 is for: no fight template shows
// twice on a floor, every room gets drawn, and the layout stays version 1's.
func TestFloorsRepeatLess(t *testing.T) {
	drawn := map[string]bool{}
	for seed := int64(1); seed <= 2000; seed++ {
		f, base := GenerateVersion(seed, 3), Generate(seed)
		seen := map[string]bool{}
		for i, r := range f.Rooms {
			if b := base.Rooms[i]; r.Pos != b.Pos || r.Doors != b.Doors || r.Cracked != b.Cracked {
				t.Fatalf("seed %d: room %d moved", seed, i)
			}
			drawn[r.Template.Name] = true
			if r.Role != RoleFight {
				continue
			}
			if seen[r.Template.Name] {
				t.Fatalf("seed %d: %s shows twice", seed, r.Template.Name)
			}
			seen[r.Template.Name] = true
		}
	}
	for _, room := range Rooms() {
		if !drawn[room.Name] {
			t.Errorf("%s never shows on 2000 floors", room.Name)
		}
	}
}
