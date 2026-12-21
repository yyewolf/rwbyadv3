package dungeons

import (
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed rooms/*.txt
var roomFS embed.FS

// Role is a role a room template can fill on a floor.
type Role string

const (
	RoleStart     Role = "start"
	RoleFight     Role = "fight"
	RoleTreasure  Role = "treasure"
	RoleAmbrosius Role = "ambrosius"
	RoleBoss      Role = "boss"
	RoleSecret    Role = "secret"
	RoleDust      Role = "dust"
)

// Room template geometry: 15×9 tiles of TileSize (960×576 world).
const (
	RoomW = 15
	RoomH = 9
)

// Dir is a direction on the floor grid: 0 N, 1 E, 2 S, 3 W.
type Dir int

const (
	DirNorth Dir = iota
	DirEast
	DirSouth
	DirWest
)

// DoorCells holds the (x, y) wall midpoint per Dir; the floor turns them into
// doors when a neighbour exists in that direction. They are always `#` in the
// template files.
var DoorCells = [4][2]int{{7, 0}, {14, 4}, {7, 8}, {0, 4}}

// inwardDoor holds the (x, y) walkable cell just inside each door.
var inwardDoor = [4][2]int{{7, 1}, {13, 4}, {7, 7}, {1, 4}}

// legend is every byte a template may use; `x` is deliberately absent: cracked
// walls are placed by the floor generator, never drawn in templates. `*` is
// the dust crystal a mine room guards.
const legend = "#.P~^dgGfB$CAo*"

// Room is one parsed room template.
type Room struct {
	Name       string
	Roles      []Role
	Difficulty int      // 1..3, fight rooms
	Since      int      // first floor version that may draw it
	Rows       []string // RoomH rows of RoomW bytes
}

// ParseRoom parses one template: header lines (`roles:`, `difficulty:`,
// `since:`) followed by RoomH grid rows.
func ParseRoom(name string, data []byte) (*Room, error) {
	r := &Room{Name: name, Since: 1}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(r.Rows) == 0 {
			if key, val, ok := strings.Cut(line, ":"); ok {
				switch strings.TrimSpace(key) {
				case "roles":
					for _, part := range strings.Split(val, ",") {
						role := Role(strings.TrimSpace(part))
						if role == "" {
							continue
						}
						if !validRole(role) {
							return nil, fmt.Errorf("room %s: unknown role %q", name, role)
						}
						r.Roles = append(r.Roles, role)
					}
					continue
				case "difficulty":
					n, err := strconv.Atoi(strings.TrimSpace(val))
					if err != nil {
						return nil, fmt.Errorf("room %s: bad difficulty %q", name, val)
					}
					r.Difficulty = n
					continue
				case "since":
					n, err := strconv.Atoi(strings.TrimSpace(val))
					if err != nil || n < 1 {
						return nil, fmt.Errorf("room %s: bad since %q", name, val)
					}
					r.Since = n
					continue
				}
			}
		}
		r.Rows = append(r.Rows, line)
	}
	return r, nil
}

func validRole(role Role) bool {
	switch role {
	case RoleStart, RoleFight, RoleTreasure, RoleAmbrosius, RoleBoss, RoleSecret, RoleDust:
		return true
	}
	return false
}

// Validate checks a room template: exact size, known tiles, sealed borders,
// walkable and connected door entrances, and each role's spawn requirements.
func (r *Room) Validate() error {
	if len(r.Rows) != RoomH {
		return fmt.Errorf("room %s: want %d rows, got %d", r.Name, RoomH, len(r.Rows))
	}
	for y, row := range r.Rows {
		if len(row) != RoomW {
			return fmt.Errorf("room %s: row %d: want %d bytes, got %d", r.Name, y, RoomW, len(row))
		}
		for x := range row {
			if !strings.ContainsRune(legend, rune(row[x])) {
				return fmt.Errorf("room %s: unknown tile %q at (%d,%d)", r.Name, row[x], x, y)
			}
		}
	}

	for x := 0; x < RoomW; x++ {
		if r.Rows[0][x] != '#' {
			return fmt.Errorf("room %s: border cell (%d,0) is %q, want #", r.Name, x, r.Rows[0][x])
		}
		if r.Rows[RoomH-1][x] != '#' {
			return fmt.Errorf("room %s: border cell (%d,%d) is %q, want #", r.Name, x, RoomH-1, r.Rows[RoomH-1][x])
		}
	}
	for y := 0; y < RoomH; y++ {
		if r.Rows[y][0] != '#' {
			return fmt.Errorf("room %s: border cell (0,%d) is %q, want #", r.Name, y, r.Rows[y][0])
		}
		if r.Rows[y][RoomW-1] != '#' {
			return fmt.Errorf("room %s: border cell (%d,%d) is %q, want #", r.Name, RoomW-1, y, r.Rows[y][RoomW-1])
		}
	}

	for _, c := range inwardDoor {
		if !r.walkable(c[0], c[1]) {
			return fmt.Errorf("room %s: cell just inside door (%d,%d) is not walkable", r.Name, c[0], c[1])
		}
	}
	if err := r.connectDoors(); err != nil {
		return err
	}

	for _, role := range r.Roles {
		if err := r.validateRole(role); err != nil {
			return err
		}
	}
	return nil
}

func (r *Room) validateRole(role Role) error {
	switch role {
	case RoleFight:
		if r.count('g')+r.count('G')+r.count('f') < 1 {
			return fmt.Errorf("room %s: fight room has no Grimm spawn", r.Name)
		}
		if r.Difficulty < 1 || r.Difficulty > 3 {
			return fmt.Errorf("room %s: fight difficulty %d, want 1..3", r.Name, r.Difficulty)
		}
	case RoleBoss:
		if n := r.count('B'); n != 1 {
			return fmt.Errorf("room %s: boss room has %d boss spawns, want exactly 1", r.Name, n)
		}
	case RoleTreasure:
		if r.count('C') < 1 {
			return fmt.Errorf("room %s: treasure room has no chest", r.Name)
		}
	case RoleAmbrosius:
		if n := r.count('A'); n != 1 {
			return fmt.Errorf("room %s: Ambrosius room has %d NPCs, want exactly 1", r.Name, n)
		}
		if n := r.count('o'); n < 2 || n > 3 {
			return fmt.Errorf("room %s: Ambrosius room has %d offers, want 2..3", r.Name, n)
		}
	case RoleSecret:
		if r.count('$') < 2 {
			return fmt.Errorf("room %s: secret room has %d Liens spots, want at least 2", r.Name, r.count('$'))
		}
	case RoleDust:
		if n := r.count('*'); n != 1 {
			return fmt.Errorf("room %s: dust room has %d crystals, want exactly 1", r.Name, n)
		}
		if r.count('g')+r.count('G')+r.count('f') < 1 {
			return fmt.Errorf("room %s: dust room has no Grimm spawn", r.Name)
		}
	case RoleStart:
		if n := r.count('g') + r.count('G') + r.count('f') + r.count('B'); n > 0 {
			return fmt.Errorf("room %s: start room has %d spawns", r.Name, n)
		}
	}
	return nil
}

// walkable reports whether an actor may stand on the cell: everything except
// walls, pillars and pits. Spikes, decoration and spawn markers are walkable.
func (r *Room) walkable(x, y int) bool {
	switch r.Rows[y][x] {
	case '#', 'P', '~':
		return false
	}
	return true
}

// connectDoors BFS-checks that all four door entrances reach each other over
// walkable cells.
func (r *Room) connectDoors() error {
	start := inwardDoor[0]
	goals := map[[2]int]bool{
		{inwardDoor[1][0], inwardDoor[1][1]}: true,
		{inwardDoor[2][0], inwardDoor[2][1]}: true,
		{inwardDoor[3][0], inwardDoor[3][1]}: true,
	}
	seen := map[[2]int]bool{{start[0], start[1]}: true}
	queue := [][2]int{start}
	deltas := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	for reached := 0; len(queue) > 0; {
		cur := queue[0]
		queue = queue[1:]
		if goals[cur] {
			reached++
			delete(goals, cur)
			if reached == 3 {
				return nil
			}
		}
		for _, d := range deltas {
			nx, ny := cur[0]+d[0], cur[1]+d[1]
			if nx < 0 || ny < 0 || nx >= RoomW || ny >= RoomH || seen[[2]int{nx, ny}] || !r.walkable(nx, ny) {
				continue
			}
			seen[[2]int{nx, ny}] = true
			queue = append(queue, [2]int{nx, ny})
		}
	}
	return fmt.Errorf("room %s: door entrances are not all connected", r.Name)
}

func (r *Room) count(c byte) int {
	n := 0
	for _, row := range r.Rows {
		n += strings.Count(row, string(c))
	}
	return n
}

// Has reports whether the room can fill the role.
func (r *Room) Has(role Role) bool {
	for _, ro := range r.Roles {
		if ro == role {
			return true
		}
	}
	return false
}

var (
	roomsOnce sync.Once
	roomList  []*Room
)

// Rooms returns every embedded room template, parsed once, sorted by Name.
func Rooms() []*Room {
	roomsOnce.Do(func() {
		entries, err := roomFS.ReadDir("rooms")
		if err != nil {
			panic(fmt.Sprintf("dungeons: embedded rooms: %v", err))
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
				continue
			}
			data, err := roomFS.ReadFile("rooms/" + e.Name())
			if err != nil {
				panic(fmt.Sprintf("dungeons: embedded room %s: %v", e.Name(), err))
			}
			room, err := ParseRoom(strings.TrimSuffix(e.Name(), ".txt"), data)
			if err != nil {
				panic(fmt.Sprintf("dungeons: embedded room %s: %v", e.Name(), err))
			}
			roomList = append(roomList, room)
		}
		sort.Slice(roomList, func(i, j int) bool { return roomList[i].Name < roomList[j].Name })
	})
	return roomList
}

// RoomsFor returns every template a floor of the version may draw for the
// role, sorted by Name. Shipped templates are frozen: active runs redraw them
// from the seed, so a new room carries `since:` with a new FloorVersion.
func RoomsFor(role Role, version int) []*Room {
	var out []*Room
	for _, room := range Rooms() {
		if room.Has(role) && room.Since <= version {
			out = append(out, room)
		}
	}
	return out
}
