package live

import (
	"math"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// eSnap is one Grimm on the wire: what the client needs to draw it.
type eSnap struct {
	ID    int      `json:"id"`
	Card  string   `json:"card"`
	Name  string   `json:"name"`
	Body  string   `json:"body"`
	Pal   []string `json:"pal"`
	X     float64  `json:"x"`
	Y     float64  `json:"y"`
	FX    float64  `json:"fx"`
	FY    float64  `json:"fy"`
	R     float64  `json:"r"`
	HP    int      `json:"hp"`
	MaxHP int      `json:"mhp"`
	State string   `json:"st"`
	Flash bool     `json:"fl,omitempty"`
	Elite bool     `json:"el,omitempty"`
	Rage  bool     `json:"rage,omitempty"`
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
	Phase  string       `json:"ph"`
	Ps     []pSnap      `json:"p"`
	Es     []eSnap      `json:"en"`
	Teles  []*telegraph `json:"tg"`
	Projs  [][5]float64 `json:"pr"` // x, y, owner, hostile, size
	Pk     []pkSnap     `json:"pk"`
	Events []event      `json:"ev"`
	Room   roomSnap     `json:"room"`
	Map    []mapRoom    `json:"map"`
}

// Snapshot renders the run as JSON with the prototype's short keys,
// positions rounded to 0.1 px. The events of the current step are included
// and stay until the next Step clears them.
func (r *Run) Snapshot(viewer string) []byte {
	s := runSnap{
		T: "s", Phase: r.phase,
		Ps:     []pSnap{},
		Es:     []eSnap{},
		Teles:  r.teles,
		Projs:  [][5]float64{},
		Pk:     []pkSnap{},
		Events: r.events,
		Room:   r.roomView(),
		Map:    r.mapView(),
	}
	for _, p := range r.playersSorted() {
		cds := make([]float64, len(p.cds))
		for i, c := range p.cds {
			cds[i] = r1(c)
		}
		s.Ps = append(s.Ps, pSnap{
			ID: p.ID, X: r1(p.Pos.X), Y: r1(p.Pos.Y), FX: r1(p.Face.X), FY: r1(p.Face.Y),
			HP: int(math.Ceil(p.HP)), MaxHP: int(p.MaxHP), Aura: int(p.Aura), MaxAu: int(p.MaxAura),
			Down: r1(p.down), Anim: p.anim, Moving: p.Move.len() > 0 && p.motion == nil, Roll: p.motion != nil,
			CDs: cds, RollCD: r1(p.rollCD), Charge: math.Floor(p.charge), Dealt: int(p.dealt), Seq: p.lastInput,
		})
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
			ID: e.ID, Card: e.Card, Name: e.Name, Body: e.Body, Pal: e.Palette,
			X: r1(e.Pos.X), Y: r1(e.Pos.Y), FX: r1(e.Face.X), FY: r1(e.Face.Y), R: e.R,
			HP: int(math.Ceil(e.HP)), MaxHP: int(e.MaxHP), State: state, Flash: e.flash > 0,
			Elite: e.Elite, Rage: e.raging,
		})
	}
	for _, pr := range r.projs {
		hostile := 0.0
		if pr.Hostile {
			hostile = 1
		}
		s.Projs = append(s.Projs, [5]float64{r1(pr.Pos.X), r1(pr.Pos.Y), float64(pr.Owner), hostile, pr.R})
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
	return mustJSON(map[string]any{
		"t": "welcome", "v": 1, "mode": "dungeon", "id": p.ID,
		"tile": TileSize, "w": w, "h": h,
		"skills": p.Skills, "speed": p.speed, "r": playerRadius,
		"roster": r.roster(), "rollCd": rollCooldown, "semFull": semblanceFull,
	})
}

// Roster renders the roster message the hub broadcasts when players join
// or leave.
func (r *Run) Roster() []byte {
	return mustJSON(map[string]any{"t": "roster", "roster": r.roster()})
}
