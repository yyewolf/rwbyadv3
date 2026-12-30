package live

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// eSnap is one Grimm on the wire: what the client needs to draw it.
type eSnap struct {
	ID    int     `json:"id"`
	Card  string  `json:"card"`
	Body  string  `json:"body"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	FX    float64 `json:"fx"`
	FY    float64 `json:"fy"`
	R     float64 `json:"r"`
	HP    int     `json:"hp"`
	MaxHP int     `json:"mhp"`
	State string  `json:"st"`
	Flash bool    `json:"fl,omitempty"`
	Elite bool    `json:"el,omitempty"`
	Rage  bool    `json:"rage,omitempty"`
}

// roomSnap tells the client which room is on screen and how to draw it.
type roomSnap struct {
	I      int      `json:"i"`
	Rows   []string `json:"rows"`
	Locked bool     `json:"locked"`
	Spk    bool     `json:"spk"`
}

// mapRoom is one room on the minimap: its floor position, whether it is
// the room the player is in, cleared or merely seen, and its role when
// that is worth showing.
type mapRoom struct {
	X int    `json:"x"`
	Y int    `json:"y"`
	S string `json:"s"` // here, cleared, seen
	R string `json:"r"`
}

// pkSnap is one pickup lying in the room: what it is, where it lies and
// how much it gives.
type pkSnap struct {
	ID string  `json:"id"`
	K  string  `json:"k"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	N  int     `json:"n"`
}

type runSnap struct {
	T      string       `json:"t"`
	Tick   int64        `json:"k"`
	Phase  string       `json:"ph"`
	Ps     []pSnap      `json:"p"`
	Es     []eSnap      `json:"en"`
	Teles  []*telegraph `json:"tg"`
	Projs  [][6]float64 `json:"pr"`
	Pk     []pkSnap     `json:"pk"`
	Events []event      `json:"ev"`

	// View is the room and the minimap, only when the step changed them: the
	// welcome carries the first one.
	View json.RawMessage `json:"view,omitempty"`
}

// viewSnap is what changes a few times a room, not twenty times a second.
type viewSnap struct {
	Room roomSnap  `json:"room"`
	Map  []mapRoom `json:"map"`
}

// refreshView renders the room and the minimap and notes whether the step
// changed them.
func (r *Run) refreshView() {
	v := mustJSON(viewSnap{r.roomView(), r.mapView()})
	r.viewNew = !bytes.Equal(v, r.view)
	r.view = v
}

// Keep holds on to a snapshot that changed the room, too.
func (r *Run) Keep() bool { return r.viewNew || r.World.Keep() }

// Snapshot renders the run as JSON with the prototype's short keys,
// positions rounded to 0.1 px. The events of the current step are included
// and stay until the next Step clears them.
func (r *Run) Snapshot(viewer string) []byte {
	s := runSnap{
		T: "s", Tick: r.ticks, Phase: r.phase,
		Ps:     []pSnap{},
		Es:     []eSnap{},
		Teles:  r.teles,
		Projs:  r.projSnaps(),
		Pk:     []pkSnap{},
		Events: r.events,
	}
	if r.viewNew {
		s.View = r.view
	}
	for _, p := range r.playersSorted() {
		s.Ps = append(s.Ps, p.snap())
	}
	for _, e := range r.liveEnemies() {
		state := e.state
		switch {
		case e.under:
			state = "under"
		case e.reel > 0:
			state = "reel"
		case e.charge != nil && e.charge.t >= 0:
			state = "charge"
		}
		s.Es = append(s.Es, eSnap{
			ID: e.ID, Card: e.Card, Body: e.Body,
			X: r1(e.Pos.X), Y: r1(e.Pos.Y), FX: r1(e.Face.X), FY: r1(e.Face.Y), R: e.R,
			HP: int(math.Ceil(e.HP)), MaxHP: int(e.MaxHP), State: state, Flash: e.flash > 0,
			Elite: e.Elite, Rage: e.raging,
		})
	}
	for _, pk := range r.loot {
		s.Pk = append(s.Pk, pkSnap{ID: pk.ID, K: pk.Kind, X: r1(pk.Pos.X), Y: r1(pk.Pos.Y), N: pk.Amount})
	}
	return mustJSON(s)
}

// roomView renders the current room: the template's rows with every
// doorway drawn as D — a floor door, an opened crack, the secret room's
// way back out — every crack still waiting as X, whether the doors are
// locked and whether the spikes are up.
func (r *Run) roomView() roomSnap {
	fr := r.floor.Rooms[r.cur]
	rows := make([]string, len(fr.Template.Rows))
	// The loot markers come off: the client draws what still lies there
	// from the pickup list, so a taken one disappears.
	for y, row := range fr.Template.Rows {
		rows[y] = strings.Map(func(c rune) rune {
			if c == '$' || c == 'C' || c == 'o' || c == '*' {
				return '.'
			}
			return c
		}, row)
	}
	// The grid says what each doorway is right now.
	for d := dungeons.Dir(0); d < 4; d++ {
		c := dungeons.DoorCells[d]
		var b byte
		switch r.grid.At(c[0], c[1]) {
		case TileDoor:
			b = 'D'
		case TileCracked:
			b = 'X'
		default:
			continue
		}
		row := []byte(rows[c[1]])
		row[c[0]] = b
		rows[c[1]] = string(row)
	}
	return roomSnap{I: r.cur, Rows: rows, Locked: r.grid.Locked, Spk: r.spikesUp()}
}

// mapView lists the rooms the fog of war has uncovered so far.
func (r *Run) mapView() []mapRoom {
	out := []mapRoom{}
	for _, fr := range r.floor.Rooms {
		if !r.seen[fr.Index] {
			continue
		}
		s := "seen"
		switch {
		case fr.Index == r.cur:
			s = "here"
		case r.cleared[fr.Index]:
			s = "cleared"
		}
		role := ""
		if fr.Role != "" && fr.Role != dungeons.RoleFight {
			role = string(fr.Role)
		}
		out = append(out, mapRoom{X: fr.Pos.X, Y: fr.Pos.Y, S: s, R: role})
	}
	return out
}

// Welcome greets one player: the dungeon protocol, the room's world, the
// player's skills and speed, the roster and the roll and semblance rules.
func (r *Run) Welcome(playerID string) []byte {
	p := r.players[playerID]
	if p == nil {
		return nil
	}
	w, h := r.grid.Size()
	return mustJSON(motions(map[string]any{
		"t": "welcome", "v": protocol, "mode": "dungeon", "id": p.ID,
		"tile": TileSize, "w": w, "h": h,
		"skills": p.Skills, "speed": p.speed, "r": playerRadius,
		"roster": r.roster(), "rollCd": rollCooldown, "semFull": semblanceFull,
		"view": json.RawMessage(r.view),
	}))
}

// Roster renders the roster message the hub broadcasts when players join
// or leave.
func (r *Run) Roster() []byte {
	return mustJSON(map[string]any{"t": "roster", "roster": r.roster()})
}
