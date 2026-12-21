package dungeons

import (
	"strings"
	"testing"
)

const openFightRoom = `roles: fight
difficulty: 1
###############
#.............#
#..P.......P..#
#.............#
#......g......#
#.............#
#..g.......g..#
#.............#
###############
`

const openBossRoom = `roles: boss
###############
#.............#
#.............#
#....P...P....#
#......B......#
#....P...P....#
#.............#
#.............#
###############
`

func setCell(row string, x int, c byte) string {
	b := []byte(row)
	b[x] = c
	return string(b)
}

func TestParseRoomOK(t *testing.T) {
	room, err := ParseRoom("test-open", []byte(openFightRoom))
	if err != nil {
		t.Fatalf("ParseRoom: %v", err)
	}
	if room.Name != "test-open" {
		t.Errorf("Name = %q, want %q", room.Name, "test-open")
	}
	if len(room.Roles) != 1 || room.Roles[0] != RoleFight {
		t.Errorf("Roles = %v, want [fight]", room.Roles)
	}
	if room.Difficulty != 1 {
		t.Errorf("Difficulty = %d, want 1", room.Difficulty)
	}
	if len(room.Rows) != RoomH {
		t.Errorf("len(Rows) = %d, want %d", len(room.Rows), RoomH)
	}
	for y, row := range room.Rows {
		if len(row) != RoomW {
			t.Errorf("len(Rows[%d]) = %d, want %d", y, len(row), RoomW)
		}
	}
	if !room.Has(RoleFight) {
		t.Error("Has(fight) = false, want true")
	}
	if room.Has(RoleBoss) {
		t.Error("Has(boss) = true, want false")
	}
	if err := room.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

const openDustRoom = `roles: dust
difficulty: 3
###############
#.....d.d.....#
#..d.......d..#
#.....G.......#
#.d....*....d.#
#.....g.......#
#..d.......d..#
#...g.....f...#
###############
`

func TestValidateDustRoom(t *testing.T) {
	room, err := ParseRoom("test-dust", []byte(openDustRoom))
	if err != nil {
		t.Fatalf("ParseRoom: %v", err)
	}
	if !room.Has(RoleDust) {
		t.Error("Has(dust) = false, want true")
	}
	if n := room.count('*'); n != 1 {
		t.Errorf("crystals = %d, want exactly 1", n)
	}
	if err := room.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(r *Room)
	}{
		{"dust without crystal", func(r *Room) {
			for y, row := range r.Rows {
				r.Rows[y] = strings.ReplaceAll(row, "*", ".")
			}
		}},
		{"dust with two crystals", func(r *Room) {
			r.Rows[1] = setCell(r.Rows[1], 7, '*')
		}},
		{"dust without Grimm", func(r *Room) {
			for y, row := range r.Rows {
				row = strings.ReplaceAll(row, "g", ".")
				row = strings.ReplaceAll(row, "G", ".")
				r.Rows[y] = strings.ReplaceAll(row, "f", ".")
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := *room
			mutated.Roles = append([]Role(nil), room.Roles...)
			mutated.Rows = append([]string(nil), room.Rows...)
			tc.mutate(&mutated)
			if err := mutated.Validate(); err == nil {
				t.Error("Validate accepted a dust room that should be rejected")
			}
		})
	}
}

func TestValidateRejects(t *testing.T) {
	base, err := ParseRoom("base", []byte(openFightRoom))
	if err != nil {
		t.Fatalf("ParseRoom: %v", err)
	}
	boss, err := ParseRoom("base-boss", []byte(openBossRoom))
	if err != nil {
		t.Fatalf("ParseRoom: %v", err)
	}

	// Isolate the north door neighbour (7,1) with pillars on its three
	// reachable sides: (6,1), (8,1) and (7,2).
	blockedDoor := []string{
		"###############",
		"#.....P.P.....#",
		"#..P...P...P..#",
		"#.............#",
		"#.............#",
		"#.............#",
		"#..g.......g..#",
		"#.............#",
		"###############",
	}
	bossWithoutB := make([]string, len(boss.Rows))
	for y, row := range boss.Rows {
		bossWithoutB[y] = strings.ReplaceAll(row, "B", ".")
	}

	cases := []struct {
		name   string
		mutate func(r *Room)
	}{
		{"wrong width", func(r *Room) { r.Rows[3] += "." }},
		{"wrong height", func(r *Room) { r.Rows = r.Rows[:RoomH-1] }},
		{"open border", func(r *Room) { r.Rows[0] = setCell(r.Rows[0], 7, '.') }},
		{"blocked door neighbour", func(r *Room) { r.Rows[1] = setCell(r.Rows[1], 7, 'P') }},
		{"unreachable door", func(r *Room) { r.Rows = blockedDoor }},
		{"boss without B", func(r *Room) { r.Roles = boss.Roles; r.Difficulty = 0; r.Rows = bossWithoutB }},
		{"fight without spawns", func(r *Room) {
			for y, row := range r.Rows {
				r.Rows[y] = strings.ReplaceAll(row, "g", ".")
			}
		}},
		{"unknown tile", func(r *Room) { r.Rows[2] = setCell(r.Rows[2], 6, 'z') }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			room := *base
			room.Roles = append([]Role(nil), base.Roles...)
			room.Rows = append([]string(nil), base.Rows...)
			tc.mutate(&room)
			if err := room.Validate(); err == nil {
				t.Errorf("Validate accepted a room that should be rejected")
			}
		})
	}
}

func TestEmbeddedRoomsValid(t *testing.T) {
	all := Rooms()
	if len(all) < 27 {
		t.Fatalf("len(Rooms()) = %d, want at least 27", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Name >= all[i].Name {
			t.Fatalf("Rooms() is not sorted by Name: %q before %q", all[i-1].Name, all[i].Name)
		}
	}

	counts := map[Role]int{}
	difficulties := map[int]int{}
	for _, room := range all {
		if err := room.Validate(); err != nil {
			t.Errorf("room %s: Validate: %v", room.Name, err)
			continue
		}
		for _, role := range room.Roles {
			counts[role]++
		}
		if room.Has(RoleFight) {
			difficulties[room.Difficulty]++
		}
	}

	if counts[RoleFight] < 20 {
		t.Errorf("fight rooms = %d, want at least 20", counts[RoleFight])
	}
	for d := 1; d <= 3; d++ {
		if difficulties[d] < 5 {
			t.Errorf("fight rooms of difficulty %d = %d, want at least 5", d, difficulties[d])
		}
	}
	if counts[RoleBoss] < 3 {
		t.Errorf("boss rooms = %d, want at least 3", counts[RoleBoss])
	}
	for _, role := range []Role{RoleStart, RoleTreasure, RoleAmbrosius, RoleSecret, RoleDust} {
		if counts[role] < 1 {
			t.Errorf("%s rooms = %d, want at least 1", role, counts[role])
		}
	}

	for _, role := range []Role{RoleFight, RoleBoss, RoleStart, RoleTreasure, RoleAmbrosius, RoleSecret, RoleDust} {
		if len(RoomsFor(role, FloorVersion)) != counts[role] {
			t.Errorf("RoomsFor(%s) = %d rooms, want %d", role, len(RoomsFor(role, FloorVersion)), counts[role])
		}
	}
}

// TestNewRoomsPlayFair holds the rooms added since version 3 to what play
// needs beyond Validate: a resumed player lands on free floor, nothing waits
// on top of a door, a giant fits where it spawns, walking Grimm and loot can
// be reached, and Ambrosius's offers are not taken by walking straight in.
func TestNewRoomsPlayFair(t *testing.T) {
	doorsAway := func(x, y int) int {
		best := RoomW + RoomH
		for _, c := range inwardDoor {
			best = min(best, max(c[0]-x, x-c[0])+max(c[1]-y, y-c[1]))
		}
		return best
	}
	for _, room := range Rooms() {
		if room.Since < 3 {
			continue
		}
		reach := map[[2]int]bool{inwardDoor[0]: true}
		for queue := [][2]int{inwardDoor[0]}; len(queue) > 0; queue = queue[1:] {
			for _, d := range dirDelta {
				n := [2]int{queue[0][0] + d[0], queue[0][1] + d[1]}
				if !reach[n] && room.walkable(n[0], n[1]) {
					reach[n] = true
					queue = append(queue, n)
				}
			}
		}
		// Obstacles shape a fight, they must not crowd it: a sixth of the
		// floor at most.
		if n, floor := room.count('P')+room.count('~'), (RoomW-2)*(RoomH-2); n*6 > floor+6 {
			t.Errorf("%s: %d of %d tiles block walking", room.Name, n, floor)
		}
		if !reach[[2]int{RoomW / 2, RoomH / 2}] {
			t.Errorf("%s: the centre, where a resumed run starts, is not free", room.Name)
		}
		if n := room.count('C'); room.Has(RoleTreasure) && n != 1 {
			t.Errorf("%s: %d chests, want 1", room.Name, n)
		}
		for _, c := range inwardDoor {
			if room.Rows[c[1]][c[0]] == '^' {
				t.Errorf("%s: spikes on the door entrance %v", room.Name, c)
			}
		}
		for y, row := range room.Rows {
			for x := range row {
				c := row[x]
				if c == '~' || (c == 'f' && !reach[[2]int{x, y}]) {
					// A flyer may hover here: a sword must reach it.
					ok := false
					for _, d := range dirDelta {
						ok = ok || reach[[2]int{x + d[0], y + d[1]}]
					}
					if !ok {
						t.Errorf("%s: a flyer over (%d,%d) is out of melee reach", room.Name, x, y)
					}
				}
				if strings.ContainsRune("gGfB", rune(c)) && doorsAway(x, y) < 3 {
					t.Errorf("%s: %q at (%d,%d) is on top of a door", room.Name, c, x, y)
				}
				if strings.ContainsRune("gGB$C*o", rune(c)) && !reach[[2]int{x, y}] {
					t.Errorf("%s: %q at (%d,%d) cannot be reached", room.Name, c, x, y)
				}
				if c == 'o' && (x == RoomW/2 || y == RoomH/2) {
					t.Errorf("%s: the offer at (%d,%d) is in a door's path", room.Name, x, y)
				}
				if c != 'G' && c != 'B' {
					continue
				}
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if !room.walkable(x+dx, y+dy) {
							t.Errorf("%s: %q at (%d,%d) does not fit", room.Name, c, x, y)
						}
					}
				}
			}
		}
	}
}
