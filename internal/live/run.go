package live

import (
	"math"
	"math/rand"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// dirVec is the unit step per dungeons.Dir: 0 N, 1 E, 2 S, 3 W.
var dirVec = [4]vec{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// oppDir returns the direction facing back.
func oppDir(d dungeons.Dir) dungeons.Dir { return dungeons.Dir((int(d) + 2) % 4) }

// tileCentre is the world centre of one grid tile.
func tileCentre(r *Run, tx, ty int) vec {
	return vec{(float64(tx) + 0.5) * TileSize, (float64(ty) + 0.5) * TileSize}
}

// Run is one dungeon floor played through: the shared combat World on top
// of the current room's tile grid, with the rooms, doors, Grimm, traps and
// win and loss the dungeon mode adds. Pure, no I/O; the hub steps it at
// 20 Hz and saves RunState whenever TakeChanged says something happened.
type Run struct {
	*World

	floor   *dungeons.Floor
	grid    *Grid
	cur     int // current room index
	cleared map[int]bool
	seen    map[int]bool
	phase   string // fight, won, lost
	level   int64  // the player's card level, sets the Grimm's level
	rarity  int    // and its rarity, the Grimm's
	spikeT  float64
	changed bool // progress worth saving happened

	view    []byte // the room and the minimap as last sent
	viewNew bool   // the last step changed them

	loot     []pickup               // the current room's pickups on the floor
	drops    []dropInfo             // the room's kill drops, in marker order
	dropsFor map[int]dropInfo       // each Grimm's drop, by wire id
	taken    []models.DungeonPickup // every pickup taken so far
	takenKey map[string]bool        // taken pickups, by "id|kind"
	opened   map[string]bool        // cracked walls opened, by "<room>-<dir>"
}

// RunState is the part of a run the database keeps: where the player is,
// which rooms are cleared, their health, which cracked walls are open and
// the pickups taken.
type RunState struct {
	Room    int
	Cleared []int
	HP      float64
	Opened  []string
	Taken   []models.DungeonPickup
}

// NewRun starts (or resumes) a run over a generated floor. With a saved
// state the player is placed in that room at its centre with their saved
// health, the cleared rooms are marked, the opened cracked walls are open
// again, and an uncleared current room spawns its Grimm again.
func NewRun(f Fighter, floor *dungeons.Floor, saved *RunState) *Run {
	r := &Run{
		floor:    floor,
		cleared:  map[int]bool{},
		seen:     map[int]bool{},
		phase:    "fight",
		level:    f.Level,
		rarity:   f.Rarity,
		takenKey: map[string]bool{},
		opened:   map[string]bool{},
	}
	if saved != nil {
		r.cur = saved.Room
		for _, i := range saved.Cleared {
			r.cleared[i] = true
		}
		for _, o := range saved.Opened {
			r.opened[o] = true
		}
		for _, p := range saved.Taken {
			r.taken = append(r.taken, p)
			r.takenKey[p.ID+"|"+p.Kind] = true
		}
	}
	r.grid = r.roomGrid(r.cur)
	r.World = newWorld(floor.Seed, r.grid, r)
	r.summon = r.callCreep
	r.perish = r.killEnemy
	r.Join(f)
	if p := r.players[f.PlayerID]; p != nil && saved != nil && saved.HP > 0 {
		p.HP = math.Min(p.MaxHP, saved.HP)
	}
	r.markSeen(r.cur)
	// An opened cracked wall has uncovered the secret room.
	if r.floor.Secret >= 0 && len(r.opened) > 0 {
		r.seen[r.floor.Secret] = true
	}
	r.buildRoom(r.cur)
	r.spawnRoomEnemies(r.cur)
	// The boss fell but the run was never paid: it is still won.
	if r.cleared[floor.Boss] {
		r.phase = "won"
	}
	r.refreshView()
	return r
}

// tileFor maps a template character to its tile; spawn markers, decoration
// spots and anything else walkable are floor.
func tileFor(c byte) Tile {
	switch c {
	case '#':
		return TileWall
	case 'P':
		return TilePillar
	case '~':
		return TilePit
	case '^':
		return TileSpikes
	case 'd':
		return TileDecor
	}
	return TileFloor
}

// roomGrid builds a room's tile grid from its template: the legend's tiles,
// then a door where the floor has a neighbour, a cracked wall where the
// secret room hides behind one — or, once opened, a plain doorway, also on
// the secret room's own side so the player can walk back out. The grid
// starts unlocked; the spawn step locks fight, dust and boss rooms.
func (r *Run) roomGrid(i int) *Grid {
	fr := r.floor.Rooms[i]
	g := NewGrid(dungeons.RoomW, dungeons.RoomH)
	for y, row := range fr.Template.Rows {
		for x := 0; x < len(row); x++ {
			g.Set(x, y, tileFor(row[x]))
		}
	}
	for d := dungeons.Dir(0); d < 4; d++ {
		c := dungeons.DoorCells[d]
		switch {
		case fr.Doors[d]:
			g.Set(c[0], c[1], TileDoor)
		case fr.Cracked[d]:
			if r.opened[openedKey(i, d)] {
				g.Set(c[0], c[1], TileDoor) // the crack was broken: a doorway
			} else {
				g.Set(c[0], c[1], TileCracked)
			}
		case i == r.floor.Secret && r.crackedOpenToward(i, d):
			g.Set(c[0], c[1], TileDoor)
		}
	}
	return g
}

// markSeen records the room and everything behind its doors as seen; the
// secret room hides until its cracked wall is opened (Task 7).
func (r *Run) markSeen(i int) {
	r.seen[i] = true
	for d := dungeons.Dir(0); d < 4; d++ {
		if !r.floor.Rooms[i].Doors[d] {
			continue
		}
		if n := r.floor.Neighbor(i, d); n != nil {
			r.seen[n.Index] = true
		}
	}
}

// entryPoint is where a player stands 1.5 tiles inside the room after
// coming through the door at face: on the door's column (or row), over the
// guaranteed walkable cell just inside it — never trapped in a door gap.
func (r *Run) entryPoint(face dungeons.Dir) vec {
	c := dungeons.DoorCells[face]
	inside := 1.5 * TileSize
	switch face {
	case dungeons.DirNorth:
		return vec{(float64(c[0]) + 0.5) * TileSize, inside}
	case dungeons.DirSouth:
		return vec{(float64(c[0]) + 0.5) * TileSize, float64(dungeons.RoomH)*TileSize - inside}
	case dungeons.DirWest:
		return vec{inside, (float64(c[1]) + 0.5) * TileSize}
	default: // east
		return vec{float64(dungeons.RoomW)*TileSize - inside, (float64(c[1]) + 0.5) * TileSize}
	}
}

// enterRoom moves the run into room i, arriving through the door at the
// face opposite the direction d the player travelled. The room's grid
// replaces the world's solids, the player stands inside, neighbours become
// seen, and an uncleared fight or boss room locks and spawns its Grimm.
func (r *Run) enterRoom(i int, d dungeons.Dir) {
	r.cur = i
	r.grid = r.roomGrid(i)
	r.World.solids = r.grid
	// The old room's Grimm, telegraphs, shots and loot stay behind.
	r.enemies, r.teles, r.projs = nil, nil, nil
	if p := r.playersSorted(); len(p) > 0 {
		p[0].Pos = r.entryPoint(oppDir(d))
		p[0].Face = dirVec[d]
	}
	r.markSeen(i)
	r.buildRoom(i)
	r.spawnRoomEnemies(i)
	r.changed = true
}

// spawnRoomEnemies fills an uncleared fight, dust or boss room: the doors
// lock and one Grimm spawns on each marker, waiting enemyWake before it
// acts.
func (r *Run) spawnRoomEnemies(i int) {
	fr := r.floor.Rooms[i]
	if role := fr.Role; role != dungeons.RoleFight && role != dungeons.RoleDust && role != dungeons.RoleBoss {
		return
	}
	if r.cleared[i] {
		return
	}
	r.grid.Locked = true
	rng := rand.New(rand.NewSource(fr.Seed))
	marker := 0
	for y, row := range fr.Template.Rows {
		for x := 0; x < len(row); x++ {
			var def *cards.Card
			behavior := map[byte]string{'g': "beast", 'G': "giant", 'f': "flyer", 'B': "boss"}[row[x]]
			switch behavior {
			case "":
				continue
			case "boss":
				def = bossGrimm(rng)
			default:
				def = grimmForBody(rng, behavior)
			}
			elite := rng.Float64() < eliteChance(fr.Template.Difficulty) && behavior != "boss" && r.level >= eliteLevel
			e := r.spawnGrimm(def, behavior, tileCentre(r, x, y), elite)
			// The first signatures come one after the other, not all at once.
			e.moveCD = 1 + 2.5*rng.Float64()
			// Its kill drop was drawn with the room's loot, in marker order.
			if marker < len(r.drops) {
				r.dropsFor[e.ID] = r.drops[marker]
			}
			marker++
		}
	}
}

// eliteChance is how often a Grimm of a room is an elite, by the room's
// difficulty.
func eliteChance(difficulty int) float64 {
	switch difficulty {
	case 2:
		return 0.15
	case 3:
		return 0.3
	}
	return 0
}

// spawnGrimm puts one Grimm in the current room, waiting enemyWake before it
// acts.
func (r *Run) spawnGrimm(def *cards.Card, behavior string, at vec, elite bool) *enemy {
	rarity, scale := max(runRarity, r.rarity), enemyHPScale
	if behavior == "boss" {
		rarity, scale = max(bossRarity, r.rarity), bossHPScale
	}
	e := newEnemy(r.id(), def, r.level, runIV, rarity, behavior)
	e.damage *= enemyDamageScale * r.threat()
	if kind, ok := grimmKinds[e.Card]; ok {
		e.move = kind.move
		if behavior != "boss" {
			scale *= kind.hp
			e.pace, e.meek = kind.pace, kind.meek
			if kind.r > 0 {
				e.R = kind.r
			}
		}
	}
	if elite {
		e.Elite = true
		e.R *= eliteSize
		e.damage *= eliteDamage
		scale *= eliteHP
	}
	if def != nil {
		e.MaxHP = float64(cards.ComputeStats(def, r.level, runIV, rarity, 0).Health) * scale * r.toughness()
	}
	e.HP = e.MaxHP
	e.timer = 0
	e.wake = enemyWake
	e.Pos = r.solids.Collide(at, e.R, e.Flying)
	r.enemies = append(r.enemies, e)
	return e
}

// strength is how far along a card is, from 0 at threatFrom to 1 at threatTo,
// rising fastest at the start.
func (r *Run) strength() float64 {
	s := float64(r.level-threatFrom) / float64(threatTo-threatFrom)
	return math.Pow(math.Max(0, math.Min(1, s)), threatCurve)
}

// threat and toughness are what the Grimm gain on a strong card, in damage
// and health: its stats outgrow theirs, a new card's do not.
func (r *Run) threat() float64    { return 1 + threatDamage*r.strength() }
func (r *Run) toughness() float64 { return 1 + threatHP*r.strength() }

// callCreep brings up a Creep a Grimm called. It carries no drop, so calling
// more never pays more.
func (r *Run) callCreep(by *enemy, at vec) {
	r.spawnGrimm(wildGrimm["creep"], "beast", at, false).caller = by.ID
}

// stepRage turns a boss at half health: it starts using its signature and
// calls a pack.
func (r *Run) stepRage() {
	for _, b := range r.liveEnemies() {
		if b.Behavior != "boss" || b.raging || b.HP > b.MaxHP/2 {
			continue
		}
		b.raging = true
		r.events = append(r.events, event{K: "rage", X: b.Pos.X, Y: b.Pos.Y, ID: b.ID})
		if r.level < eliteLevel {
			continue
		}
		for i := range ragePack {
			side := b.Face.rotate(math.Pi/2 + math.Pi*float64(i))
			r.callCreep(b, b.Pos.add(side.mul(b.R+50)))
		}
	}
}

// --- the run's rules -------------------------------------------------------

func (r *Run) fighting() bool { return r.phase == "fight" }

func (r *Run) beforeHit(p *player, e *enemy) {}

// afterHit grows the player's semblance like the arena's and marks a Grimm
// dead once its health is gone; the last one standing clears the room, and
// the boss's death wins the run.
func (r *Run) afterHit(p *player, e *enemy, dmg float64) {
	p.charge = math.Min(semblanceFull, p.charge+dmg*chargePerDmg)
	if e.HP <= 0 {
		r.killEnemy(e)
	}
}

// playerDown ends the run: no respawns in a dungeon.
func (r *Run) playerDown(p *player) {
	r.phase = "lost"
	r.teles = nil
}

func (r *Run) spawnPoint(p *player) vec {
	return vec{float64(dungeons.RoomW) * TileSize / 2, float64(dungeons.RoomH) * TileSize / 2}
}

// killEnemy marks a Grimm dead, drops its Liens where it fell — the same
// drop a rebuilt Grimm would carry, so a taken one is never paid twice —
// wins the run when it was the boss, and clears the room when nothing is
// left standing.
func (r *Run) killEnemy(e *enemy) {
	if e.dead {
		return
	}
	e.dead = true
	// Its telegraphs die with it; shots already in flight keep going.
	r.dropTeles(e)
	if d, ok := r.dropsFor[e.ID]; ok && !r.takenKey[d.id+"|"+kindLiens] {
		r.loot = append(r.loot, pickup{ID: d.id, Kind: kindLiens, Amount: d.amt, Pos: e.Pos})
	}
	if e.Behavior == "boss" {
		r.phase = "won"
		r.teles = nil
	}
	// The boss takes the room with it, whatever it called.
	if e.Behavior == "boss" || len(r.liveEnemies()) == 0 {
		r.clearRoom()
	}
}

// clearRoom marks the current fight, dust or boss room cleared: the doors
// open, everyone is healed a share of their max health, and the progress is
// worth saving.
func (r *Run) clearRoom() {
	fr := r.floor.Rooms[r.cur]
	if fr.Role != dungeons.RoleFight && fr.Role != dungeons.RoleDust && fr.Role != dungeons.RoleBoss {
		return
	}
	if r.cleared[r.cur] {
		return
	}
	r.cleared[r.cur] = true
	r.grid.Locked = false
	for _, p := range r.playersSorted() {
		p.HP = math.Min(p.MaxHP, p.HP+clearHeal*p.MaxHP)
	}
	r.events = append(r.events, event{K: "clear", X: float64(dungeons.RoomW) * TileSize / 2, Y: float64(dungeons.RoomH) * TileSize / 2})
	r.changed = true
}

// Step advances the run by dt seconds (the hub ticks at 1/tickRate): the
// spike clock, the combat, the enemies back onto the grid, then the doors.
// Events raised so far are cleared here, not by Snapshot.
func (r *Run) Step(dt float64) {
	r.beginStep(dt)
	defer r.endStep()
	defer r.refreshView()
	if r.phase != "fight" {
		// The run stays won or lost: the hub owns the end screen.
		return
	}
	r.openSlashes()
	shots := r.beginWalls()
	r.stepSpikes(dt)
	r.stepCombat(dt)
	r.stepRage()
	r.endWalls(dt, shots)
	r.stepPickups()
	r.stepDoors()
}

// Over reports whether the run has ended.
func (r *Run) Over() bool { return r.phase != "fight" }

// Won reports whether the run was won.
func (r *Run) Won() bool { return r.phase == "won" }

// stepSpikes advances the spike cycle clock; whoever stands on a spike
// tile when they rise is hurt once for that cycle.
func (r *Run) stepSpikes(dt float64) {
	cycle := int(r.spikeT / spikePeriod)
	r.spikeT += dt
	if int(r.spikeT/spikePeriod) > cycle {
		r.spikeRise()
	}
}

// spikesUp reports whether the spikes are out right now.
func (r *Run) spikesUp() bool { return math.Mod(r.spikeT, spikePeriod) < spikeUp }

func (r *Run) spikeRise() {
	for _, p := range r.playersSorted() {
		if p.down > 0 || (p.motion != nil && p.motion.invuln) {
			continue // a roll or dash sails over the spikes
		}
		if r.onSpikes(p.Pos) {
			r.hurtPlayer(p, spikeDamage*p.MaxHP)
		}
	}
	for _, e := range r.liveEnemies() {
		if e.airborne() || e.under || !r.onSpikes(e.Pos) {
			continue
		}
		e.HP = math.Max(0, e.HP-spikeDamage*e.MaxHP)
		e.flash = 0.08
		if e.HP <= 0 {
			r.killEnemy(e)
		}
	}
}

func (r *Run) onSpikes(p vec) bool {
	tx, ty := r.grid.TileAt(p)
	return r.grid.At(tx, ty) == TileSpikes
}

// stepDoors moves a player through an open doorway: once their centre is
// inside the door cell, the next room begins. A cracked wall that was
// opened is a doorway too — the secret room has no Doors of its own, only
// the cell its neighbour's opened crack leads to.
func (r *Run) stepDoors() {
	if r.grid.Locked {
		return
	}
	for _, p := range r.playersSorted() {
		if p.down > 0 {
			continue
		}
		tx, ty := r.grid.TileAt(p.Pos)
		for d := dungeons.Dir(0); d < 4; d++ {
			c := dungeons.DoorCells[d]
			if c[0] != tx || c[1] != ty || r.grid.At(tx, ty) != TileDoor {
				continue
			}
			if n := r.floor.Neighbor(r.cur, d); n != nil {
				r.enterRoom(n.Index, d)
				return
			}
		}
	}
}

// State renders the part of the run the database keeps.
func (r *Run) State() RunState {
	st := RunState{Room: r.cur, Cleared: []int{}, Opened: []string{}, Taken: []models.DungeonPickup{}}
	for i := range r.cleared {
		st.Cleared = append(st.Cleared, i)
	}
	sort.Ints(st.Cleared)
	for k := range r.opened {
		st.Opened = append(st.Opened, k)
	}
	sort.Strings(st.Opened)
	st.Taken = append(st.Taken, r.taken...)
	if ps := r.playersSorted(); len(ps) > 0 {
		// 0 means a run that never started, which begins at full health.
		st.HP = math.Max(1, ps[0].HP)
	}
	return st
}

// TakeChanged reports whether progress worth saving happened since the
// previous call: true once, then false until the next change.
func (r *Run) TakeChanged() bool {
	c := r.changed
	r.changed = false
	return c
}
