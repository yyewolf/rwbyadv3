package live

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// newRunWithRole returns a run standing in a room of the given role, trying
// seeds in order so the helper is deterministic.
func newRunWithRole(t *testing.T, role dungeons.Role) (*Run, int) {
	t.Helper()
	loadCards(t)
	for s := int64(1); s < 300; s++ {
		floor := dungeons.Generate(s)
		for _, fr := range floor.Rooms {
			if fr.Role != role {
				continue
			}
			r := NewRun(fighter("p", "ruby"), floor, nil)
			enterRoomByAnyDoor(t, r, fr.Index)
			return r, fr.Index
		}
	}
	t.Fatalf("no seed has a %s room", role)
	return nil, 0
}

// newRunBesideSecret returns a run standing in a room whose wall toward the
// secret room is cracked, with that room's index and the direction toward
// the secret. Seeds are tried in order.
func newRunBesideSecret(t *testing.T) (*Run, int, dungeons.Dir) {
	t.Helper()
	loadCards(t)
	for s := int64(1); s < 300; s++ {
		floor := dungeons.Generate(s)
		if floor.Secret < 0 {
			continue
		}
		for _, fr := range floor.Rooms {
			if fr.Index == floor.Secret {
				continue
			}
			for d := dungeons.Dir(0); d < 4; d++ {
				if !fr.Cracked[d] {
					continue
				}
				r := NewRun(fighter("p", "ruby"), floor, nil)
				enterRoomByAnyDoor(t, r, fr.Index)
				return r, fr.Index, d
			}
		}
	}
	t.Fatal("no seed has a room beside the secret")
	return nil, 0, 0
}

// walkIntoFight moves the player through a door into a fight room next to
// the start.
func walkIntoFight(t *testing.T, r *Run) {
	t.Helper()
	for d := dungeons.Dir(0); d < 4; d++ {
		if n := r.floor.Neighbor(0, d); n != nil && n.Role == dungeons.RoleFight {
			walkThroughDoor(t, r, d)
			return
		}
	}
	t.Fatal("no fight room next to the start")
}

// mustPickup finds a live pickup by id, failing the test when it is gone.
func mustPickup(t *testing.T, r *Run, id string) pickup {
	t.Helper()
	for _, pk := range r.loot {
		if pk.ID == id {
			return pk
		}
	}
	t.Fatalf("no pickup %s is lying in the room", id)
	return pickup{}
}

// countPickups counts a run's live pickups whose id starts with prefix.
func countPickups(r *Run, prefix string) int {
	n := 0
	for _, pk := range r.loot {
		if strings.HasPrefix(pk.ID, prefix) {
			n++
		}
	}
	return n
}

// takePickup walks the player onto a pickup and steps until it is taken.
func takePickup(t *testing.T, r *Run, pk pickup) {
	t.Helper()
	p := r.players["p"]
	p.Pos = pk.Pos
	before := len(r.taken)
	for i := 0; i < 10 && len(r.taken) == before; i++ {
		r.Step(tick)
	}
	if len(r.taken) == before {
		t.Fatalf("the pickup %s was never taken", pk.ID)
	}
}

// lootTuples renders a run's live pickups for comparison.
func lootTuples(r *Run) []string {
	out := make([]string, 0, len(r.loot))
	for _, pk := range r.loot {
		out = append(out, fmt.Sprintf("%s %s %d", pk.ID, pk.Kind, pk.Amount))
	}
	return out
}

// dropTuples renders a run's kill drops for comparison.
func dropTuples(r *Run) []string {
	out := make([]string, 0, len(r.loot))
	for _, pk := range r.loot {
		if strings.Contains(pk.ID, "-k") {
			out = append(out, fmt.Sprintf("%s %d", pk.ID, pk.Amount))
		}
	}
	return out
}

func TestKillDropsLiens(t *testing.T) {
	r := newRun(t)
	walkIntoFight(t, r)
	p := r.players["p"]
	e := r.enemies[0]
	r.hitEnemy(p, e, 1e9)
	if !e.dead {
		t.Fatal("the Grimm survived a lethal hit")
	}
	drop, ok := r.dropsFor[e.ID]
	if !ok {
		t.Fatal("the kill carried no drop")
	}
	pk := mustPickup(t, r, drop.id)
	if pk.Kind != "liens" {
		t.Errorf("drop kind %q, want liens", pk.Kind)
	}
	if pk.Amount < 10 {
		t.Errorf("drop amount %d, want at least 10", pk.Amount)
	}
	if pk.Pos != e.Pos {
		t.Errorf("drop at %v, want where the Grimm died (%v)", pk.Pos, e.Pos)
	}
	// The snapshot lists it for the client to draw.
	snap := map[string]any{}
	if err := json.Unmarshal(r.Snapshot("p"), &snap); err != nil {
		t.Fatal(err)
	}
	listed := false
	if pks, ok := snap["pk"].([]any); ok {
		for _, it := range pks {
			if m, ok := it.(map[string]any); ok && m["id"] == drop.id {
				listed = true
			}
		}
	}
	if !listed {
		t.Error("the snapshot does not list the drop")
	}
	// Taking it records it once, under the same id.
	liens, boxes := r.Loot()
	if liens != 0 || len(boxes) != 0 {
		t.Fatalf("loot before taking: %d liens, %v", liens, boxes)
	}
	takePickup(t, r, pk)
	liens, boxes = r.Loot()
	if liens != pk.Amount || len(boxes) != 0 {
		t.Errorf("loot after taking: %d liens, %v, want %d", liens, boxes, pk.Amount)
	}
	st := r.State()
	if len(st.Taken) != 1 || st.Taken[0].ID != drop.id || st.Taken[0].Amount != pk.Amount {
		t.Errorf("taken %+v, want one %s of %d", st.Taken, drop.id, pk.Amount)
	}
}

func TestPickupTakenOnce(t *testing.T) {
	r := newRun(t)
	walkIntoFight(t, r)
	p := r.players["p"]
	e := r.enemies[0]
	r.hitEnemy(p, e, 1e9)
	pk := mustPickup(t, r, r.dropsFor[e.ID].id)
	takePickup(t, r, pk)
	// The take event names the amount.
	picks := 0
	for _, ev := range r.events {
		if ev.K == "pick" {
			picks++
			if ev.N != pk.Amount {
				t.Errorf("pick event amount %d, want %d", ev.N, pk.Amount)
			}
		}
	}
	if picks != 1 {
		t.Errorf("%d pick events, want 1", picks)
	}
	liens, _ := r.Loot()
	n := len(r.taken)
	// Standing on the spot takes nothing more.
	r.Step(tick)
	r.Step(tick)
	if got, _ := r.Loot(); got != liens || len(r.taken) != n {
		t.Errorf("the pickup was taken twice: %d liens, %d taken", got, len(r.taken))
	}
}

func TestChestGivesBoxes(t *testing.T) {
	r, idx := newRunWithRole(t, dungeons.RoleTreasure)
	chest := fmt.Sprintf("r%d-c", idx)
	kinds := map[string]int{}
	for _, pk := range r.loot {
		if pk.ID != chest {
			t.Errorf("unexpected pickup %q in the treasure room", pk.ID)
			continue
		}
		if pk.Kind != "box:classic" {
			t.Errorf("chest kind %q, want a classic box", pk.Kind)
		}
		kinds[pk.Kind] += pk.Amount
	}
	total := 0
	for _, n := range kinds {
		total += n
	}
	if total < 1 || total > 3 {
		t.Errorf("the chest holds %d boxes, want 1..3", total)
	}
	// Taking the chest records every box it held.
	var pos vec
	have := false
	for _, pk := range r.loot {
		if pk.ID == chest {
			pos, have = pk.Pos, true
		}
	}
	if !have {
		t.Fatal("the treasure room has no chest")
	}
	p := r.players["p"]
	p.Pos = pos
	for i := 0; i < 10 && len(r.taken) == 0; i++ {
		r.Step(tick)
	}
	if len(r.taken) == 0 {
		t.Fatal("the chest was never taken")
	}
	liens, boxes := r.Loot()
	if liens != 0 {
		t.Errorf("the chest gave %d liens", liens)
	}
	if len(boxes) != len(kinds) {
		t.Errorf("loot holds %d box kinds, want %d", len(boxes), len(kinds))
	}
	for k, n := range kinds {
		if boxes[k] != n {
			t.Errorf("loot boxes[%q] = %d, want %d", k, boxes[k], n)
		}
	}
	st := r.State()
	sum := map[string]int{}
	for _, tp := range st.Taken {
		sum[tp.Kind] += tp.Amount
	}
	if len(sum) != len(kinds) {
		t.Errorf("the state holds %d box kinds, want %d", len(sum), len(kinds))
	}
	for k, n := range kinds {
		if sum[k] != n {
			t.Errorf("state taken[%q] = %d, want %d", k, sum[k], n)
		}
	}
}

func TestAmbrosiusTakingOneRemovesOthers(t *testing.T) {
	r, idx := newRunWithRole(t, dungeons.RoleAmbrosius)
	prefix := fmt.Sprintf("r%d-o", idx)
	var offers []pickup
	for _, pk := range r.loot {
		if strings.HasPrefix(pk.ID, prefix) {
			offers = append(offers, pk)
		}
	}
	if len(offers) != 3 {
		t.Fatalf("%d offers on the pedestals, want 3", len(offers))
	}
	for _, o := range offers {
		switch {
		case o.Kind == "liens":
			if o.Amount < 100 || o.Amount > 450 {
				t.Errorf("offer %q holds %d liens, want 100..450", o.ID, o.Amount)
			}
		case o.Kind == "box:classic":
			if o.Amount < 1 || o.Amount > 3 {
				t.Errorf("offer %q holds %d boxes, want 1..3", o.ID, o.Amount)
			}
		default:
			t.Errorf("offer %q kind %q, want liens or box:classic", o.ID, o.Kind)
		}
	}
	// Taking one removes the others for good.
	takePickup(t, r, mustPickup(t, r, offers[0].ID))
	if len(r.taken) != 1 {
		t.Fatalf("%d pickups taken, want 1", len(r.taken))
	}
	if n := countPickups(r, prefix); n != 0 {
		t.Errorf("%d offers left after taking one, want 0", n)
	}
	// Re-entering never re-offers them, and they are never paid.
	enterRoomByAnyDoor(t, r, idx)
	if n := countPickups(r, prefix); n != 0 {
		t.Errorf("%d offers came back after re-entering, want 0", n)
	}
	liens, boxes := r.Loot()
	taken := r.taken[0]
	if taken.Kind == "liens" {
		if liens != taken.Amount || len(boxes) != 0 {
			t.Errorf("loot %d liens %v, want %d liens", liens, boxes, taken.Amount)
		}
	} else {
		if liens != 0 || boxes[taken.Kind] != taken.Amount {
			t.Errorf("loot %d liens %v, want %d of %s", liens, boxes, taken.Amount, taken.Kind)
		}
	}
}

func TestCrackedWallOpensOnHit(t *testing.T) {
	r, nb, d := newRunBesideSecret(t)
	c := dungeons.DoorCells[d]
	if got := r.grid.At(c[0], c[1]); got != TileCracked {
		t.Fatalf("the wall toward the secret is %v, want cracked", got)
	}
	sp := r.floor.Rooms[r.floor.Secret].Pos
	for _, m := range r.mapView() {
		if m.X == sp.X && m.Y == sp.Y {
			t.Fatal("the secret room is listed before the wall broke")
		}
	}
	// A melee arc into the wall opens it.
	p := r.players["p"]
	in := dirVec[oppDir(d)]
	p.Pos = tileCentre(r, c[0]+int(in.X), c[1]+int(in.Y))
	p.Face = dirVec[d]
	r.Input("p", Input{T: "sk", I: 0, FX: p.Face.X, FY: p.Face.Y})
	r.Step(tick)
	if got := r.grid.At(c[0], c[1]); got != TileDoor {
		t.Fatalf("the cracked wall is %v after a hit, want an open doorway", got)
	}
	if !r.TakeChanged() {
		t.Error("opening the wall did not flag progress")
	}
	listed := false
	for _, m := range r.mapView() {
		if m.X == sp.X && m.Y == sp.Y {
			listed = true
		}
	}
	if !listed {
		t.Error("the secret room is not on the minimap after the wall opened")
	}
	st := r.State()
	want := fmt.Sprintf("%d-%d", nb, d)
	has := false
	for _, o := range st.Opened {
		if o == want {
			has = true
		}
	}
	if !has {
		t.Errorf("opened %v, want %q", st.Opened, want)
	}
}

func TestCrackedWallOpensOnRoll(t *testing.T) {
	r, _, d := newRunBesideSecret(t)
	c := dungeons.DoorCells[d]
	p := r.players["p"]
	in := dirVec[oppDir(d)]
	p.Pos = tileCentre(r, c[0]+int(in.X), c[1]+int(in.Y))
	p.Face = dirVec[d]
	r.Input("p", Input{T: "roll"})
	for i := 0; i < 60; i++ {
		r.Step(tick)
		if r.grid.At(c[0], c[1]) == TileDoor {
			break
		}
	}
	if got := r.grid.At(c[0], c[1]); got != TileDoor {
		t.Fatalf("the cracked wall is %v after a roll into it, want an open doorway", got)
	}
}

func TestSecretRoomDoublesLiens(t *testing.T) {
	r, _, d := newRunBesideSecret(t)
	secret := r.floor.Secret
	// The opened crack is a doorway into the room, and its way back out is
	// open too.
	r.openCracked(r.cur, d)
	r.enterRoom(secret, d)
	out := oppDir(d)
	if got := r.grid.At(dungeons.DoorCells[out][0], dungeons.DoorCells[out][1]); got != TileDoor {
		t.Errorf("the way out of the secret room is %v, want an open doorway", got)
	}
	spots := 0
	for _, pk := range r.loot {
		if !strings.HasPrefix(pk.ID, fmt.Sprintf("r%d-s", secret)) {
			continue
		}
		spots++
		if pk.Amount%2 != 0 {
			t.Errorf("spot %q holds %d liens, want an even, doubled amount", pk.ID, pk.Amount)
		}
		if h := pk.Amount / 2; h < 30 || h > 120 {
			t.Errorf("spot %q holds %d liens, want 2× a 30..120 draw", pk.ID, pk.Amount)
		}
	}
	if spots != 3 {
		t.Errorf("%d lien spots in the secret room, want 3", spots)
	}
}

func TestRunRestoreSkipsTaken(t *testing.T) {
	r, idx := newRunWithRole(t, dungeons.RoleSecret)
	prefix := fmt.Sprintf("r%d-s", idx)
	if countPickups(r, prefix) == 0 {
		t.Fatal("the secret room has no lien spot")
	}
	var spot pickup
	for _, pk := range r.loot {
		if strings.HasPrefix(pk.ID, prefix) {
			spot = pk
			break
		}
	}
	takePickup(t, r, spot)
	st := r.State()
	if len(st.Taken) != 1 {
		t.Fatalf("%d pickups in the saved state, want 1", len(st.Taken))
	}
	r2 := NewRun(fighter("p", "ruby"), r.floor, &st)
	if mustPickupOK(r2, spot.ID) {
		t.Error("the taken spot was offered again after the restore")
	}
	if left := countPickups(r2, prefix); left != 2 {
		t.Errorf("%d spots left after the restore, want the 2 untaken ones", left)
	}
	if liens, _ := r2.Loot(); liens != spot.Amount {
		t.Errorf("restored loot %d liens, want the taken %d", liens, spot.Amount)
	}
}

// mustPickupOK reports whether a pickup id is lying in the run's room.
func mustPickupOK(r *Run, id string) bool {
	for _, pk := range r.loot {
		if pk.ID == id {
			return true
		}
	}
	return false
}

func TestRunRestoreResetsUnclearedRoom(t *testing.T) {
	r := newRun(t)
	walkIntoFight(t, r)
	p := r.players["p"]
	p.HP = p.MaxHP * 0.42
	e := r.enemies[0]
	r.hitEnemy(p, e, 1)
	if e.HP >= e.MaxHP {
		t.Fatal("the test hit did no damage")
	}
	st := r.State()
	r2 := NewRun(fighter("p", "ruby"), r.floor, &st)
	if r2.cur != st.Room {
		t.Errorf("restored into room %d, want %d", r2.cur, st.Room)
	}
	if len(r2.enemies) != spawnCount(r, st.Room) {
		t.Errorf("%d Grimm after the restore, want %d", len(r2.enemies), spawnCount(r, st.Room))
	}
	for _, e2 := range r2.enemies {
		if e2.HP != e2.MaxHP {
			t.Errorf("Grimm %d came back at %v/%v health", e2.ID, e2.HP, e2.MaxHP)
		}
	}
	p2 := r2.players["p"]
	if p2 == nil {
		t.Fatal("the player did not join the restored run")
	}
	if p2.HP != st.HP {
		t.Errorf("health %v after the restore, want the saved %v", p2.HP, st.HP)
	}
	want := vec{float64(dungeons.RoomW) * TileSize / 2, float64(dungeons.RoomH) * TileSize / 2}
	if p2.Pos != want {
		t.Errorf("player at %v after the restore, want the room centre", p2.Pos)
	}
}

func TestPickupAmountsDeterministic(t *testing.T) {
	loadCards(t)
	var floor *dungeons.Floor
	var fight, crackRoom int
	var crackDir dungeons.Dir
	for s := int64(1); s < 300 && floor == nil; s++ {
		f := dungeons.Generate(s)
		if f.Secret < 0 {
			continue
		}
		for _, fr := range f.Rooms {
			if fr.Index == f.Secret {
				continue
			}
			if fr.Role == dungeons.RoleFight && fight == 0 {
				fight = fr.Index
			}
			for d := dungeons.Dir(0); d < 4; d++ {
				if fr.Cracked[d] {
					floor, crackRoom, crackDir = f, fr.Index, d
				}
			}
		}
	}
	if floor == nil {
		t.Fatal("no seed has a secret room beside a room")
	}
	r1 := NewRun(fighter("p", "ruby"), floor, nil)
	r2 := NewRun(fighter("p", "ruby"), floor, nil)
	// The secret room's spots offer the same amounts both times.
	r1.openCracked(crackRoom, crackDir)
	r1.enterRoom(floor.Secret, crackDir)
	r2.openCracked(crackRoom, crackDir)
	r2.enterRoom(floor.Secret, crackDir)
	if !reflect.DeepEqual(lootTuples(r1), lootTuples(r2)) {
		t.Errorf("the same secret room offered %v and %v", lootTuples(r1), lootTuples(r2))
	}
	// A rebuilt Grimm drops the same amount again.
	enterRoomByAnyDoor(t, r1, fight)
	enterRoomByAnyDoor(t, r2, fight)
	r1.hitEnemy(r1.players["p"], r1.enemies[0], 1e9)
	r2.hitEnemy(r2.players["p"], r2.enemies[0], 1e9)
	if !reflect.DeepEqual(dropTuples(r1), dropTuples(r2)) {
		t.Errorf("the same Grimm dropped %v and %v", dropTuples(r1), dropTuples(r2))
	}
}

// newRunInDustRoom returns a run standing in a floor's dust mine, trying
// seeds in order so the helper is deterministic. Only a version 2 floor
// holds a mine.
func newRunInDustRoom(t *testing.T) (*Run, int) {
	t.Helper()
	loadCards(t)
	for s := int64(1); s < 300; s++ {
		floor := dungeons.GenerateVersion(s, dungeons.FloorVersion)
		if floor.Dust < 0 {
			continue
		}
		r := NewRun(fighter("p", "ruby"), floor, nil)
		enterRoomByAnyDoor(t, r, floor.Dust)
		return r, floor.Dust
	}
	t.Fatal("no seed has a dust room")
	return nil, 0
}

// TestDustRoomCrystal: a mine's crystal lies on its marker as one pickup of
// the new dust kind, the same amount on every rebuild, and taking it
// records it in the run's Taken list once.
func TestDustRoomCrystal(t *testing.T) {
	r, idx := newRunInDustRoom(t)
	id := fmt.Sprintf("r%d-d", idx)
	pk := mustPickup(t, r, id)
	if pk.Kind != kindDust {
		t.Errorf("crystal kind %q, want %q", pk.Kind, kindDust)
	}
	if pk.Amount != 1 && pk.Amount != 2 {
		t.Errorf("crystal amount %d, want 1 or 2", pk.Amount)
	}

	// A rebuilt room offers the same crystal again.
	r2 := NewRun(fighter("p", "ruby"), r.floor, nil)
	enterRoomByAnyDoor(t, r2, idx)
	if pk2 := mustPickup(t, r2, id); pk2.Amount != pk.Amount {
		t.Errorf("the same mine offered %d and %d crystals", pk.Amount, pk2.Amount)
	}

	// The Grimm guard it: clear them, then walk over the crystal. Taking it
	// records it once and removes it from the floor.
	for _, e := range r.enemies {
		r.hitEnemy(r.players["p"], e, 1e9)
	}
	takePickup(t, r, pk)
	st := r.State()
	if len(st.Taken) != 1 || st.Taken[0].ID != id || st.Taken[0].Kind != kindDust || st.Taken[0].Amount != pk.Amount {
		t.Errorf("taken %+v, want one %s of %d", st.Taken, id, pk.Amount)
	}
	if mustPickupOK(r, id) {
		t.Error("the crystal is still lying there after being taken")
	}
}

// TestDustRoomCrystalAmounts pins the double-crystal roll: over 2000 dust
// rooms the share of crystals worth 2 stays near DustDoubleChance, and no
// room ever holds more than one.
func TestDustRoomCrystalAmounts(t *testing.T) {
	const rooms = 2000
	doubles, found := 0, 0
	for s := int64(1); found < rooms && s < 1<<20; s++ {
		floor := dungeons.GenerateVersion(s, dungeons.FloorVersion)
		if floor.Dust < 0 {
			continue
		}
		found++
		// A bare run over the floor is enough to draw a room's loot.
		r := &Run{floor: floor}
		pickups, _ := r.roomLoot(floor.Dust)
		n := 0
		for _, pk := range pickups {
			if pk.Kind != kindDust {
				continue
			}
			n++
			if pk.ID != fmt.Sprintf("r%d-d", floor.Dust) {
				t.Errorf("crystal id %q, want r%d-d", pk.ID, floor.Dust)
			}
			if pk.Amount != 1 && pk.Amount != 2 {
				t.Errorf("crystal amount %d, want 1 or 2", pk.Amount)
			}
			if pk.Amount == 2 {
				doubles++
			}
		}
		if n != 1 {
			t.Errorf("seed %d's mine holds %d crystals, want 1", s, n)
		}
	}
	if found < rooms {
		t.Fatalf("only %d dust rooms over the seeds tried, want %d", found, rooms)
	}
	share := float64(doubles) / rooms
	if share < 0.20 || share > 0.30 {
		t.Errorf("%.3f of %d crystals were worth 2, want 0.20..0.30", share, rooms)
	}
}
