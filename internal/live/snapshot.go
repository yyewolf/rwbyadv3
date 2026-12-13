package live

import (
	"encoding/json"
	"math"
)

type pSnap struct {
	ID     int       `json:"id"`
	X      float64   `json:"x"`
	Y      float64   `json:"y"`
	FX     float64   `json:"fx"`
	FY     float64   `json:"fy"`
	HP     int       `json:"hp"`
	MaxHP  int       `json:"mhp"`
	Aura   int       `json:"au"`
	MaxAu  int       `json:"mau"`
	Down   float64   `json:"dn,omitempty"`
	Anim   string    `json:"a"`
	Moving bool      `json:"mv,omitempty"`
	Roll   bool      `json:"rl,omitempty"`
	CDs    []float64 `json:"cd"`
	RollCD float64   `json:"rcd"`
	Charge float64   `json:"ch"`
	Dealt  int       `json:"dl"`
	Seq    int       `json:"sq"`
}

type bSnap struct {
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
	Rage  bool     `json:"rage,omitempty"`
}

type snapshot struct {
	T      string       `json:"t"`
	Phase  string       `json:"ph"`
	Left   float64      `json:"tl"`
	Boss   bSnap        `json:"b"`
	Ps     []pSnap      `json:"p"`
	Teles  []*telegraph `json:"tg"`
	Projs  [][3]float64 `json:"pr"`
	Events []event      `json:"ev"`
}

func r1(f float64) float64 { return math.Round(f*10) / 10 }

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// Snapshot renders the fight as JSON with the prototype's short keys,
// positions rounded to 0.1 px. Players farther than one screen (700 px)
// from the viewer are left out of 3 snapshots out of 4 once a fight has
// more than 24 players. The events of the current step are included and
// stay until the next Step clears them.
func (f *Fight) Snapshot(viewer string) []byte {
	b := f.boss
	s := snapshot{
		T: "s", Phase: f.phase, Left: r1(f.timeLeft),
		Boss: bSnap{Card: b.Card, Name: b.Name, Body: b.Body, Pal: b.Palette, X: r1(b.Pos.X), Y: r1(b.Pos.Y), FX: r1(b.Face.X), FY: r1(b.Face.Y),
			R: b.R, HP: int(math.Ceil(b.HP)), MaxHP: int(b.MaxHP), State: b.state, Flash: b.flash > 0, Rage: f.enraged()},
		Teles: f.teles, Events: f.events,
	}
	if b.charge != nil {
		s.Boss.State = "charge"
	}
	throttle := len(f.players) > 24 && f.ticks%4 != 0
	view := f.players[viewer]
	for _, p := range f.playersSorted() {
		if throttle && p != view && view != nil && p.Pos.dist(view.Pos) > 700 {
			continue
		}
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
	for _, pr := range f.projs {
		s.Projs = append(s.Projs, [3]float64{r1(pr.Pos.X), r1(pr.Pos.Y), float64(pr.Owner)})
	}
	return mustJSON(s)
}

// Welcome greets one player: the protocol version, the world, its pillars,
// the player's skills and speed, the current roster and the roll and
// semblance rules the client needs.
func (f *Fight) Welcome(playerID string) []byte {
	p := f.players[playerID]
	if p == nil {
		return nil
	}
	return mustJSON(map[string]any{
		"t": "welcome", "v": 1, "id": p.ID, "w": worldW, "h": worldH, "wall": wall, "pillars": pillars,
		"skills": p.Skills, "speed": p.speed, "r": playerRadius, "roster": f.roster(),
		"rollCd": rollCooldown, "semFull": semblanceFull,
	})
}

type rosterEntry struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Card    string   `json:"card"`
	Body    string   `json:"body"`
	Palette []string `json:"pal"`
	Skills  []skill  `json:"skills"`
}

func (f *Fight) roster() []rosterEntry {
	var out []rosterEntry
	for _, p := range f.playersSorted() {
		out = append(out, rosterEntry{ID: p.ID, Name: p.Name, Card: p.Card, Body: p.Body, Palette: p.Palette, Skills: p.Skills})
	}
	return out
}

// Roster renders the roster message the hub broadcasts when players join
// or leave.
func (f *Fight) Roster() []byte {
	return mustJSON(map[string]any{"t": "roster", "roster": f.roster()})
}
