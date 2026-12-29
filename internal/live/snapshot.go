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
	Age    float64   `json:"sa"` // seconds since that input arrived
}

type bSnap struct {
	Card  string  `json:"card"`
	Name  string  `json:"name"`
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
	Rage  bool    `json:"rage,omitempty"`
}

type snapshot struct {
	T      string       `json:"t"`
	Tick   int64        `json:"k"`
	Phase  string       `json:"ph"`
	Left   float64      `json:"tl"`
	Boss   bSnap        `json:"b"`
	Ps     []pSnap      `json:"p"`
	Teles  []*telegraph `json:"tg"`
	Projs  [][6]float64 `json:"pr"`
	Events []event      `json:"ev"`
}

// protocol is the wire format's version. A client built for another one
// reloads its page.
const protocol = 2

// snap renders one player for the wire.
func (p *player) snap() pSnap {
	cds := make([]float64, len(p.cds))
	for i, c := range p.cds {
		cds[i] = r2(c)
	}
	return pSnap{
		ID: p.ID, X: r1(p.Pos.X), Y: r1(p.Pos.Y), FX: r1(p.Face.X), FY: r1(p.Face.Y),
		HP: int(math.Ceil(p.HP)), MaxHP: int(p.MaxHP), Aura: int(p.Aura), MaxAu: int(p.MaxAura),
		Down: r1(p.down), Anim: p.anim, Moving: p.Move.len() > 0 && p.motion == nil, Roll: p.motion != nil,
		CDs: cds, RollCD: r2(p.rollCD), Charge: math.Floor(p.charge), Dealt: int(p.dealt),
		Seq: p.lastInput, Age: math.Round(p.ackAge*1000) / 1000,
	}
}

// projSnaps renders the shots in flight: x, y, their speed on each axis, 1 for
// a hostile one, and the size. The client flies them on between snapshots.
func (w *World) projSnaps() [][6]float64 {
	out := make([][6]float64, 0, len(w.projs))
	for _, pr := range w.projs {
		hostile := 0.0
		if pr.Hostile {
			hostile = 1
		}
		out = append(out, [6]float64{r1(pr.Pos.X), r1(pr.Pos.Y), math.Round(pr.Vel.X), math.Round(pr.Vel.Y), hostile, pr.R})
	}
	return out
}

// Keep reports whether the current snapshot says something no later one
// repeats, so it must reach even a client that is behind.
func (w *World) Keep() bool { return len(w.events) > 0 }

// motions tells the client how far and how long a roll and a dash go.
func motions(m map[string]any) map[string]any {
	m["roll"] = map[string]float64{"dist": rollDistance, "time": rollTime}
	m["dash"] = map[string]float64{"dist": dashDistance, "time": dashTime}
	return m
}

func r2(f float64) float64 { return math.Round(f*100) / 100 }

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
		T: "s", Tick: f.ticks, Phase: f.phase, Left: r1(f.timeLeft),
		Boss: bSnap{Card: b.Card, Name: b.Name, Body: b.Body, X: r1(b.Pos.X), Y: r1(b.Pos.Y), FX: r1(b.Face.X), FY: r1(b.Face.Y),
			R: b.R, HP: int(math.Ceil(b.HP)), MaxHP: int(b.MaxHP), State: b.state, Flash: b.flash > 0, Rage: f.enraged(b)},
		Teles: f.teles, Projs: f.projSnaps(), Events: f.events,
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
		s.Ps = append(s.Ps, p.snap())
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
	return mustJSON(motions(map[string]any{
		"t": "welcome", "v": protocol, "id": p.ID, "w": worldW, "h": worldH, "wall": wall, "pillars": pillars,
		"skills": p.Skills, "speed": p.speed, "r": playerRadius, "roster": f.roster(),
		"rollCd": rollCooldown, "semFull": semblanceFull,
	}))
}

type rosterEntry struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Card    string   `json:"card"`
	Body    string   `json:"body"`
	Palette []string `json:"pal"`
	Skills  []skill  `json:"skills"`
}

// Roster renders the roster message the hub broadcasts when players join
// or leave.
func (f *Fight) Roster() []byte {
	return mustJSON(map[string]any{"t": "roster", "roster": f.roster()})
}
