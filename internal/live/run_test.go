package live

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// newRun builds a run whose start room has a fight-room neighbour, so the
// door tests always have somewhere to walk to. Seeds are tried in order,
// so the helper is deterministic.
func newRun(t *testing.T) *Run {
	t.Helper()
	loadCards(t)
	for s := int64(1); s < 300; s++ {
		floor := dungeons.Generate(s)
		for d := dungeons.Dir(0); d < 4; d++ {
			if n := floor.Neighbor(0, d); n != nil && n.Role == dungeons.RoleFight {
				return NewRun(fighter("p", "ruby"), floor, nil)
			}
		}
	}
	t.Fatal("no seed has a fight room next to the start")
	return nil
}

// faceOfDoor returns the direction of room i's first door.
func faceOfDoor(r *Run, i int) dungeons.Dir {
	for d := dungeons.Dir(0); d < 4; d++ {
		if r.floor.Rooms[i].Doors[d] {
			return d
		}
	}
	return dungeons.DirNorth
}

// enterRoomByAnyDoor moves the run into room i through one of its doors.
func enterRoomByAnyDoor(t *testing.T, r *Run, i int) {
	t.Helper()
	r.enterRoom(i, oppDir(faceOfDoor(r, i)))
}

// newRunWithTile returns a run standing in a room whose grid holds want,
// plus that tile's centre. It tries seeds in order, so it is deterministic.
func newRunWithTile(t *testing.T, want Tile) (*Run, vec) {
	t.Helper()
	for s := int64(1); s < 300; s++ {
		floor := dungeons.Generate(s)
		var room *dungeons.FloorRoom
		for _, fr := range floor.Rooms {
			if fr.Role == dungeons.RoleSecret {
				continue
			}
			for _, row := range fr.Template.Rows {
				for x := 0; x < len(row); x++ {
					if tileFor(row[x]) == want {
						room = fr
					}
				}
			}
			if room != nil {
				break
			}
		}
		if room == nil {
			continue
		}
		r := NewRun(fighter("p", "ruby"), floor, nil)
		enterRoomByAnyDoor(t, r, room.Index)
		for i, tile := range r.grid.Tiles {
			if tile == want {
				return r, tileCentre(r, i%int(r.grid.W), i/int(r.grid.W))
			}
		}
	}
	t.Fatalf("no seed has a room with tile %v", want)
	return nil, vec{}
}

// walkThroughDoor places the player on the cell just inside the room's door
// at face d and walks them through it. It fails the test when the player
// never reaches the next room.
func walkThroughDoor(t *testing.T, r *Run, face dungeons.Dir) {
	t.Helper()
	p := r.players["p"]
	c := dungeons.DoorCells[face]
	switch face {
	case dungeons.DirNorth:
		p.Pos = tileCentre(r, c[0], c[1]+1)
	case dungeons.DirSouth:
		p.Pos = tileCentre(r, c[0], c[1]-1)
	case dungeons.DirWest:
		p.Pos = tileCentre(r, c[0]+1, c[1])
	default:
		p.Pos = tileCentre(r, c[0]-1, c[1])
	}
	mv := [2]float64{}
	switch face {
	case dungeons.DirNorth:
		mv = [2]float64{0, -1}
	case dungeons.DirEast:
		mv = [2]float64{1, 0}
	case dungeons.DirSouth:
		mv = [2]float64{0, 1}
	case dungeons.DirWest:
		mv = [2]float64{-1, 0}
	}
	before := r.cur
	r.Input("p", Input{T: "mv", X: mv[0], Y: mv[1]})
	for i := 0; i < 100 && r.cur == before; i++ {
		r.Step(tick)
	}
	if r.cur == before {
		t.Fatalf("the player never walked through the door at face %d", face)
	}
	r.Input("p", Input{T: "mv", X: 0, Y: 0})
}

// spawnCount counts a template's Grimm markers.
func spawnCount(r *Run, i int) int {
	n := 0
	for _, row := range r.floor.Rooms[i].Template.Rows {
		for x := 0; x < len(row); x++ {
			switch row[x] {
			case 'g', 'G', 'f', 'B':
				n++
			}
		}
	}
	return n
}

func TestRunStartsInStartRoom(t *testing.T) {
	r := newRun(t)
	if r.cur != 0 {
		t.Fatalf("start room %d, want 0", r.cur)
	}
	if r.grid.Locked {
		t.Error("the start room is locked")
	}
	if len(r.enemies) != 0 {
		t.Errorf("%d enemies in the start room, want 0", len(r.enemies))
	}
	if r.Over() {
		t.Error("a fresh run reports over")
	}
	p := r.players["p"]
	if p == nil {
		t.Fatal("the player did not join")
	}
	if p.Pos != (vec{float64(dungeons.RoomW) * TileSize / 2, float64(dungeons.RoomH) * TileSize / 2}) {
		t.Errorf("player at %v, want the room centre", p.Pos)
	}
}

func TestEnterFightRoomLocksAndSpawns(t *testing.T) {
	r := newRun(t)
	face, next := dungeons.DirNorth, -1
	for d := dungeons.Dir(0); d < 4; d++ {
		if n := r.floor.Neighbor(0, d); n != nil && n.Role == dungeons.RoleFight {
			face, next = d, n.Index
			break
		}
	}
	if next < 0 {
		t.Fatal("no fight room next to the start")
	}
	walkThroughDoor(t, r, face)
	if r.cur != next {
		t.Fatalf("current room %d, want %d", r.cur, next)
	}
	if !r.grid.Locked {
		t.Error("the fight room did not lock")
	}
	if want := spawnCount(r, next); len(r.enemies) != want {
		t.Errorf("%d enemies spawned, want %d", len(r.enemies), want)
	}
	for _, e := range r.enemies {
		if e.wake != enemyWake {
			t.Errorf("enemy %d wake %v, want %v", e.ID, e.wake, enemyWake)
		}
		if e.dead {
			t.Errorf("enemy %d spawned dead", e.ID)
		}
	}
	if len(r.teles) != 0 {
		t.Fatal("a telegraph exists before any enemy can act")
	}
	// Nobody acts during the spawn delay: no telegraphs and no movement.
	pos := map[int]vec{}
	for _, e := range r.enemies {
		pos[e.ID] = e.Pos
	}
	for i := 0; i < 10; i++ {
		r.Step(tick)
	}
	if len(r.teles) != 0 {
		t.Error("an enemy telegraphed during its spawn delay")
	}
	for _, e := range r.enemies {
		if e.Pos != pos[e.ID] {
			t.Errorf("enemy %d moved during its spawn delay", e.ID)
		}
	}
}

func TestEnterRoomPlacesPlayerInside(t *testing.T) {
	r := newRun(t)
	face := dungeons.DirNorth
	for d := dungeons.Dir(0); d < 4; d++ {
		if n := r.floor.Neighbor(0, d); n != nil && n.Role == dungeons.RoleFight {
			face = d
			break
		}
	}
	walkThroughDoor(t, r, face)
	p := r.players["p"]
	tx, ty := r.grid.TileAt(p.Pos)
	if got := r.grid.At(tx, ty); got != TileFloor {
		t.Errorf("player standing on tile %v at (%d,%d), want floor", got, tx, ty)
	}
	for _, c := range dungeons.DoorCells {
		if c[0] == tx && c[1] == ty {
			t.Errorf("player left standing in the door cell (%d,%d)", tx, ty)
		}
	}
	// The player is not stuck: walking still moves them.
	before := p.Pos
	r.Input("p", Input{T: "mv", X: 1, Y: 0})
	r.Step(tick)
	if p.Pos == before {
		t.Error("the player could not move after the transition")
	}
}

func TestClearUnlocksAndHeals(t *testing.T) {
	r := newRun(t)
	face := dungeons.DirNorth
	for d := dungeons.Dir(0); d < 4; d++ {
		if n := r.floor.Neighbor(0, d); n != nil && n.Role == dungeons.RoleFight {
			face = d
			break
		}
	}
	walkThroughDoor(t, r, face)
	if !r.TakeChanged() {
		t.Error("entering a room did not flag progress")
	}
	if r.TakeChanged() {
		t.Error("TakeChanged fired twice for one change")
	}
	p := r.players["p"]
	p.HP = p.MaxHP * 0.9
	for _, e := range r.liveEnemies() {
		r.hitEnemy(p, e, 1e9)
	}
	if n := len(r.liveEnemies()); n != 0 {
		t.Fatalf("%d enemies survived a lethal hit", n)
	}
	if r.grid.Locked {
		t.Error("the room stayed locked after clearing")
	}
	if !r.cleared[r.cur] {
		t.Error("the room was not marked cleared")
	}
	if want := math.Min(p.MaxHP, p.MaxHP*0.9+clearHeal*p.MaxHP); p.HP != want {
		t.Errorf("hp %v after the clear, want %v (15%% of max, capped)", p.HP, want)
	}
	if !r.TakeChanged() {
		t.Error("clearing the room did not flag progress")
	}
	if r.TakeChanged() {
		t.Error("TakeChanged fired twice for the clear")
	}
	clears := 0
	for _, ev := range r.events {
		if ev.K == "clear" {
			clears++
		}
	}
	if clears != 1 {
		t.Errorf("%d clear events, want 1", clears)
	}
}

func TestKnockoutLosesRun(t *testing.T) {
	r := newRun(t)
	p := r.players["p"]
	r.hurtPlayer(p, 1e9)
	if r.phase != "lost" {
		t.Fatalf("phase %q after a knockout, want lost", r.phase)
	}
	if !r.Over() {
		t.Error("Over() false after a knockout")
	}
	if r.Won() {
		t.Error("Won() true after a knockout")
	}
	// A knocked-out player never respawns: the run is over.
	for i := 0; i < int(knockoutTime/tick)+5; i++ {
		r.Step(tick)
	}
	if r.phase != "lost" {
		t.Errorf("phase %q after the knockout timer, want still lost", r.phase)
	}
	if p.down <= 0 {
		t.Error("the downed player respawned")
	}
}

func TestBossKillWinsRun(t *testing.T) {
	r := newRun(t)
	boss := r.floor.Boss
	if boss <= 0 {
		t.Fatalf("boss room %d, want a room other than the start", boss)
	}
	enterRoomByAnyDoor(t, r, boss)
	if r.cur != boss {
		t.Fatalf("current room %d, want %d", r.cur, boss)
	}
	if !r.grid.Locked {
		t.Error("the boss room did not lock")
	}
	p := r.players["p"]
	for _, e := range r.liveEnemies() {
		r.hitEnemy(p, e, 1e9)
	}
	if r.phase != "won" {
		t.Fatalf("phase %q after the boss died, want won", r.phase)
	}
	if !r.Over() || !r.Won() {
		t.Errorf("Over %v Won %v after the boss died, want true, true", r.Over(), r.Won())
	}
}

func TestSpikesHurtOncePerCycle(t *testing.T) {
	r, spot := newRunWithTile(t, TileSpikes)
	for _, e := range r.enemies {
		e.wake = 1e9 // nobody acts during the test
	}
	p := r.players["p"]
	p.Aura = 0
	p.Pos = spot
	if tx, ty := r.grid.TileAt(p.Pos); r.grid.At(tx, ty) != TileSpikes {
		t.Fatalf("player not on a spike tile: %v", r.grid.At(tx, ty))
	}
	r.spikeT = spikePeriod - 0.02
	r.Step(0.05)
	dmg := spikeDamage * p.MaxHP * 100 / (100 + p.armor)
	want := p.MaxHP - dmg
	if p.HP != want {
		t.Fatalf("hp %v after the spikes rose, want %v", p.HP, want)
	}
	// The spikes stay up for a while: standing there hurts no more this cycle.
	for i := 0; i < 10; i++ {
		r.Step(tick)
	}
	if p.HP != want {
		t.Errorf("hp %v, want %v: the spikes hurt twice in one cycle", p.HP, want)
	}
	// The next cycle hurts once more.
	r.spikeT = 2*spikePeriod - 0.02
	r.Step(0.05)
	if p.HP != want-dmg {
		t.Errorf("hp %v after the second rise, want %v", p.HP, want-dmg)
	}
}

func TestRollingOverSpikesIsSafe(t *testing.T) {
	r, spot := newRunWithTile(t, TileSpikes)
	for _, e := range r.enemies {
		e.wake = 1e9
	}
	p := r.players["p"]
	p.Aura = 0
	p.Pos = spot
	p.motion = &motion{dir: vec{1, 0}, total: 1, dist: 0, invuln: true}
	r.spikeT = spikePeriod - 0.02
	r.Step(0.05)
	if p.HP != p.MaxHP {
		t.Errorf("hp %v after rolling over rising spikes, want %v", p.HP, p.MaxHP)
	}
}

func TestFlyerCrossesPits(t *testing.T) {
	r, pit := newRunWithTile(t, TilePit)
	ptx, pty := int(pit.X/TileSize), int(pit.Y/TileSize)
	flyer := newEnemy(901, cards.Cards["nevermore"], r.level, runIV, runRarity, "flyer")
	if !flyer.Flying {
		t.Fatal("the flyer is not flying")
	}
	flyer.Pos = pit
	if fx, fy := r.grid.TileAt(r.collideEnemy(flyer, pit)); fx != ptx || fy != pty {
		t.Errorf("the flyer was pushed off the pit: %v → (%d,%d)", pit, fx, fy)
	}
	beast := newEnemy(902, cards.Cards["beowolf"], r.level, runIV, runRarity, "beast")
	beast.Pos = pit
	if bx, by := r.grid.TileAt(r.collideEnemy(beast, pit)); bx == ptx && by == pty {
		t.Errorf("the walker stayed on the pit: (%d,%d)", bx, by)
	}
}

func TestMinimapFog(t *testing.T) {
	r := newRun(t)
	var snap struct {
		Room struct {
			I      int      `json:"i"`
			Rows   []string `json:"rows"`
			Locked bool     `json:"locked"`
			Spk    bool     `json:"spk"`
		} `json:"room"`
		Map []struct {
			X int    `json:"x"`
			Y int    `json:"y"`
			S string `json:"s"`
			R string `json:"r"`
		} `json:"map"`
	}
	if err := json.Unmarshal(r.Snapshot("p"), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Room.I != 0 {
		t.Errorf("snapshot room %d, want 0", snap.Room.I)
	}
	if len(snap.Room.Rows) != dungeons.RoomH {
		t.Errorf("snapshot has %d room rows, want %d", len(snap.Room.Rows), dungeons.RoomH)
	}
	if snap.Room.Locked {
		t.Error("the start room is locked in the snapshot")
	}

	want := map[[2]int]string{{0, 0}: "here"}
	wantRole := map[[2]int]string{}
	// The start room is a non-fight role, so the minimap shows it.
	if r.floor.Rooms[0].Role != "" && r.floor.Rooms[0].Role != dungeons.RoleFight {
		wantRole[[2]int{0, 0}] = string(r.floor.Rooms[0].Role)
	}
	for d := dungeons.Dir(0); d < 4; d++ {
		n := r.floor.Neighbor(0, d)
		if n == nil {
			continue
		}
		want[[2]int{n.Pos.X, n.Pos.Y}] = "seen"
		if n.Role != "" && n.Role != dungeons.RoleFight {
			wantRole[[2]int{n.Pos.X, n.Pos.Y}] = string(n.Role)
		}
	}
	if len(snap.Map) != len(want) {
		t.Errorf("the minimap lists %d rooms, want %d", len(snap.Map), len(want))
	}
	for _, m := range snap.Map {
		s, ok := want[[2]int{m.X, m.Y}]
		if !ok {
			t.Errorf("unexpected room (%d,%d) on the minimap", m.X, m.Y)
			continue
		}
		if m.S != s {
			t.Errorf("room (%d,%d) state %q, want %q", m.X, m.Y, m.S, s)
		}
		if role := wantRole[[2]int{m.X, m.Y}]; m.R != role {
			t.Errorf("room (%d,%d) role %q, want %q", m.X, m.Y, m.R, role)
		}
	}
	if r.floor.Secret >= 0 {
		sp := r.floor.Rooms[r.floor.Secret].Pos
		for _, m := range snap.Map {
			if m.X == sp.X && m.Y == sp.Y {
				t.Error("the secret room is listed before its wall is opened")
			}
		}
	}
}

// Leaving a room leaves its enemies, telegraphs and shots behind: nothing
// follows the player through the door.
func TestEnterRoomLeavesOldRoomBehind(t *testing.T) {
	r := newRun(t)
	ghost := newEnemy(r.id(), randomGrimm(r.rng), 10, 50, 1, "beast")
	ghost.dead = true
	r.enemies = append(r.enemies, ghost)
	r.teles = append(r.teles, &telegraph{Kind: "circle", R: 50, T: 1, Total: 1, src: ghost, mult: 1})
	r.projs = append(r.projs, &projectile{ID: r.id(), Hostile: true, Life: 4})
	var next *dungeons.FloorRoom
	var face dungeons.Dir
	for d := dungeons.Dir(0); d < 4; d++ {
		if n := r.floor.Neighbor(0, d); n != nil {
			next, face = n, d
			break
		}
	}
	r.enterRoom(next.Index, face)
	for _, e := range r.enemies {
		if e == ghost {
			t.Fatal("the previous room's enemy followed the player")
		}
	}
	if len(r.teles) != 0 || len(r.projs) != 0 {
		t.Fatalf("telegraphs %d, projectiles %d carried over; want 0", len(r.teles), len(r.projs))
	}
}

// rowsHave reports whether any template row holds the character c.
func rowsHave(rows []string, c byte) bool {
	for _, row := range rows {
		for x := 0; x < len(row); x++ {
			if row[x] == c {
				return true
			}
		}
	}
	return false
}

// spotBeside returns a walkable spot dist pixels from e, never a door cell.
// ok is false when the Grimm is walled in on every side.
func spotBeside(r *Run, e *enemy, dist float64) (vec, bool) {
	for _, off := range [4]vec{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		pos := e.Pos.add(off.mul(dist))
		tx, ty := r.grid.TileAt(pos)
		if t := r.grid.At(tx, ty); t != TileFloor && t != TileDecor {
			continue
		}
		door := false
		for _, c := range dungeons.DoorCells {
			if c[0] == tx && c[1] == ty {
				door = true
			}
		}
		if door {
			continue
		}
		return pos, true
	}
	return vec{}, false
}

// freezeGrimm stops every Grimm where it stands: no walking, no attacks,
// no telegraphs left hanging in the air.
func freezeGrimm(r *Run) {
	r.teles = nil
	for _, e := range r.enemies {
		e.wake = 1e9
		e.state = "idle"
		e.timer = 0
		e.charge = nil
	}
}

// TestRunBalance is the first balance pass: with a level-20 Ruby-like card,
// a level-matched beast dies in 3–8 uses of skill 0, and a beast's lunge
// takes 5–18% of the player's max health. Several seeds are measured so
// more than one Grimm card lands in the check.
func TestRunBalance(t *testing.T) {
	loadCards(t)
	cases := 0
	for s := int64(1); s < 300 && cases < 6; s++ {
		floor := dungeons.Generate(s)
		face, next := dungeons.DirNorth, -1
		for d := dungeons.Dir(0); d < 4; d++ {
			n := floor.Neighbor(0, d)
			if n == nil || n.Role != dungeons.RoleFight || !rowsHave(n.Template.Rows, 'g') {
				continue
			}
			face, next = d, n.Index
			break
		}
		if next < 0 {
			continue
		}
		r := NewRun(fighter("p", "ruby"), floor, nil)
		walkThroughDoor(t, r, face)
		var beast *enemy
		for _, e := range r.liveEnemies() {
			// The plain ones: an Ursa is tougher and an elite too, by design.
			if e.Behavior == "beast" && !e.meek && !e.Elite && grimmKinds[e.Card].hp <= 1.1 {
				beast = e
				break
			}
		}
		if beast == nil {
			continue
		}
		p := r.players["p"]

		// The lunge: stand 70 px ahead of the beast with the aura drained
		// and let it wind up. The Grimm starts at its spawn marker with its
		// initial cooldown cut, so it attacks without wandering first.
		freezeGrimm(r)
		spot, ok := spotBeside(r, beast, 70)
		if !ok {
			continue
		}
		cases++
		beast.wake = 0
		p.Pos = spot
		p.Face = beast.Pos.sub(spot).norm()
		p.Aura = 0
		p.HP = p.MaxHP
		hurt := 0.0
		for i := 0; i < 40 && hurt == 0; i++ {
			hp := p.HP
			r.Step(tick)
			if p.HP < hp {
				hurt = hp - p.HP
			}
		}
		if hurt == 0 {
			t.Fatalf("seed %d: the %s never lunged", s, beast.Card)
		}
		if frac := hurt / p.MaxHP; frac < 0.05 || frac > 0.18 {
			t.Errorf("seed %d: the %s's lunge took %.1f%% of max health, want 5–18%%", s, beast.Card, frac*100)
		}

		// The kill: a level-matched beast dies in 3–8 uses of skill 0.
		freezeGrimm(r)
		beast.wake = 0
		beast.HP = beast.MaxHP
		p.HP, p.Aura = p.MaxHP, p.MaxAura
		uses := 0
		for !beast.dead && uses < 12 {
			spot, ok := spotBeside(r, beast, 48)
			if !ok {
				t.Fatalf("seed %d: no floor beside the %s", s, beast.Card)
			}
			p.Pos = spot
			p.Face = beast.Pos.sub(spot).norm()
			r.Input("p", Input{T: "sk", I: 0, FX: p.Face.X, FY: p.Face.Y})
			if p.cds[0] > 0 {
				uses++
			}
			for i := 0; i < 16 && p.cds[0] > 0; i++ {
				r.Step(tick)
			}
		}
		if !beast.dead {
			t.Errorf("seed %d: the %s survived %d uses of skill 0", s, beast.Card, uses)
		} else if uses < 3 || uses > 8 {
			t.Errorf("seed %d: the %s died in %d uses of skill 0, want 3–8", s, beast.Card, uses)
		}
	}
	if cases == 0 {
		t.Fatal("no seed has a beast in the fight room next to the start")
	}
}

// A killed Grimm stops acting: it never winds up again, and its telegraph
// already on the floor is taken back instead of landing.
func TestDeadGrimmStopsAttacking(t *testing.T) {
	r := newRun(t)
	walkIntoFight(t, r)
	p := r.players["p"]
	p.MaxHP, p.HP = 1e9, 1e9
	e := r.enemies[0]
	for _, o := range r.enemies[1:] {
		o.dead = true // only e is left to kill
	}
	// Awake, ready to strike, the player in reach.
	for _, g := range r.enemies {
		g.wake, g.state, g.timer = 0, "idle", 0
	}
	p.Pos = e.Pos.add(vec{e.R + playerRadius + 4, 0})
	r.tele(e, &telegraph{Kind: "circle", X: p.Pos.X, Y: p.Pos.Y, R: 60, Total: 0.5, mult: 1})
	r.killEnemy(e)
	if len(r.teles) != 0 {
		t.Fatalf("%d telegraphs still armed after the kill", len(r.teles))
	}
	hp := p.HP
	for range 5 * tickRate {
		r.Step(tick)
		if len(r.teles) != 0 {
			t.Fatal("a dead Grimm armed a telegraph")
		}
	}
	if p.HP != hp {
		t.Errorf("the player lost %.0f health to a dead Grimm", hp-p.HP)
	}
}

// The room's rows carry no loot markers: the client draws the pickups from
// the pickup list, so a taken one leaves the screen.
func TestRoomViewDropsLootMarkers(t *testing.T) {
	r, _ := newRunWithRole(t, dungeons.RoleTreasure)
	for _, c := range []byte{'$', 'C', 'o'} {
		if rowsHave(r.roomView().Rows, c) {
			t.Errorf("the room's rows still draw %q", c)
		}
	}
}
