package live

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The kinds a run's pickups are recorded under. The payout maps the box
// kinds onto real loot boxes and pays the dust kind's crystals on a won
// run. Grimm boxes merged into the classic ones, so a chest's classic
// pickup carries both counts.
const (
	kindLiens      = "liens"
	kindBoxClassic = "box:classic"
	kindBoxRare    = "box:rare"
	kindDust       = "dust"
)

// pickup is one thing lying in the current room, waiting to be walked over.
type pickup struct {
	ID     string // r<room>-s/k/c/o/b, the same every rebuild
	Kind   string
	Amount int
	Pos    vec
}

// dropInfo is the kill drop a room's Grimm carries: drawn with the room's
// loot in marker order, so a rebuilt Grimm pays the same.
type dropInfo struct {
	id  string
	amt int
}

// lootScale is a room's loot multiplier: a quarter more per difficulty.
func lootScale(difficulty int) float64 {
	return 1 + 0.25*float64(difficulty)
}

// openedKey names a room's cracked wall toward a direction, the key the run
// state and the database record it under.
func openedKey(i int, d dungeons.Dir) string {
	return fmt.Sprintf("%d-%d", i, d)
}

// isOffer reports whether a pickup id names one of Ambrosius's offers.
func isOffer(id string) bool {
	i := strings.IndexByte(id, '-')
	return i > 0 && i+1 < len(id) && id[i+1] == 'o'
}

// buildRoom draws the room's pickups and its Grimm's kill drops from the
// room's seed. Every entry redraws in marker order, so a rebuild offers the
// same amounts; what was taken (or declined) is left out.
func (r *Run) buildRoom(i int) {
	r.loot, r.drops = r.roomLoot(i)
	r.dropsFor = make(map[int]dropInfo, len(r.drops))
}

// roomLoot draws one room's loot from its seed: kill-drop amounts keyed by
// spawn-marker order, and the pickups lying on their markers — Liens spots,
// the chest's boxes, Ambrosius's offers, the secret room's rare box, the
// mine room's Dust crystal. The floor's version picks the draw; what was
// taken (or declined) is left out.
func (r *Run) roomLoot(i int) ([]pickup, []dropInfo) {
	var out []pickup
	var drops []dropInfo
	if r.floor.Version >= 4 {
		out, drops = r.roomLootV4(i)
	} else {
		out, drops = r.roomLootV3(i)
	}

	// A declined set of Ambrosius offers never comes back: once any offer of
	// the room was taken, the whole set is gone for good. Pickups already
	// recorded are left out too.
	prefix := fmt.Sprintf("r%d-o", i)
	declined := false
	for _, p := range r.taken {
		if strings.HasPrefix(p.ID, prefix) {
			declined = true
			break
		}
	}
	kept := out[:0]
	for _, p := range out {
		if declined && strings.HasPrefix(p.ID, prefix) {
			continue
		}
		if r.takenKey[p.ID+"|"+p.Kind] {
			continue
		}
		kept = append(kept, p)
	}
	return kept, drops
}

// markerTable is the loot one template marker rolls on a version 4 floor,
// nil for a marker that holds none. scale is the room's loot multiplier;
// a secret room pays its Liens spots double.
func markerTable(marker byte, scale float64, secret bool) lootkit.Entry[string] {
	switch marker {
	case 'g', 'G', 'f', 'B':
		return lootkit.Amount(kindLiens, lootkit.Scale(lootkit.Uniform(10, 40), scale))
	case '$':
		spot := lootkit.Scale(lootkit.Uniform(30, 120), scale)
		if secret {
			spot = lootkit.Scale(spot, 2)
		}
		return lootkit.Amount(kindLiens, spot)
	case 'C':
		return lootkit.Amount(kindBoxClassic, lootkit.Uniform(1, 3))
	case 'o':
		return lootkit.OneOf(
			lootkit.Weight(1, lootkit.Amount(kindLiens, lootkit.Uniform(100, 450))),
			lootkit.Weight(1, lootkit.Amount(kindBoxClassic, lootkit.Uniform(1, 3))),
		)
	case '*':
		return lootkit.All(lootkit.Item(kindDust), lootkit.Chance(dungeons.DustDoubleChance, lootkit.Item(kindDust)))
	}
	return nil
}

// secretTable is the rare box a secret room may hold.
func secretTable() lootkit.Entry[string] {
	return lootkit.Chance(rareBoxChance, lootkit.Item(kindBoxRare))
}

// roomLootV4 rolls one room's marker tables in marker order from the
// room's loot seed, so a rebuild offers the same amounts, and lays each
// drop on its marker.
func (r *Run) roomLootV4(i int) ([]pickup, []dropInfo) {
	fr := r.floor.Rooms[i]
	rng := rand.New(rand.NewSource(fr.Seed ^ lootSeed))
	secret := fr.Role == dungeons.RoleSecret
	scale := lootScale(fr.Template.Difficulty)

	var out []pickup
	var drops []dropInfo
	spots, offers := 0, 0
	for y, row := range fr.Template.Rows {
		for x := 0; x < len(row); x++ {
			table := markerTable(row[x], scale, secret)
			if table == nil {
				continue
			}
			rolled := lootkit.Roll(rng, table)
			pos := tileCentre(r, x, y)
			switch row[x] {
			case 'g', 'G', 'f', 'B':
				drops = append(drops, dropInfo{
					id:  fmt.Sprintf("r%d-k%d", i, len(drops)),
					amt: lootkit.Count(rolled, kindLiens),
				})
			case '$':
				for _, d := range rolled {
					out = append(out, pickup{ID: fmt.Sprintf("r%d-s%d", i, spots), Kind: d.Item, Amount: d.N, Pos: pos})
				}
				spots++
			case 'C':
				for _, d := range rolled {
					out = append(out, pickup{ID: fmt.Sprintf("r%d-c", i), Kind: d.Item, Amount: d.N, Pos: pos})
				}
			case 'o':
				for _, d := range rolled {
					out = append(out, pickup{ID: fmt.Sprintf("r%d-o%d", i, offers), Kind: d.Item, Amount: d.N, Pos: pos})
				}
				offers++
			case '*':
				out = append(out, pickup{ID: fmt.Sprintf("r%d-d", i), Kind: kindDust, Amount: lootkit.Count(rolled, kindDust), Pos: pos})
			}
		}
	}
	if secret && len(lootkit.Roll(rng, secretTable())) > 0 {
		out = append(out, pickup{
			ID: fmt.Sprintf("r%d-b", i), Kind: kindBoxRare, Amount: 1,
			Pos: vec{float64(dungeons.RoomW) * TileSize / 2, float64(dungeons.RoomH) * TileSize / 2},
		})
	}
	return out, drops
}

// roomLootV3 draws one room's loot as floors before version 4 did, kept
// unchanged so a run started on such a floor rebuilds the pickups its
// player saw.
func (r *Run) roomLootV3(i int) ([]pickup, []dropInfo) {
	fr := r.floor.Rooms[i]
	rng := rand.New(rand.NewSource(fr.Seed ^ lootSeed))
	secret := fr.Role == dungeons.RoleSecret
	scale := lootScale(fr.Template.Difficulty)

	var out []pickup
	var drops []dropInfo
	spots, offers := 0, 0
	for y, row := range fr.Template.Rows {
		for x := 0; x < len(row); x++ {
			switch row[x] {
			case 'g', 'G', 'f', 'B':
				drops = append(drops, dropInfo{
					id:  fmt.Sprintf("r%d-k%d", i, len(drops)),
					amt: int(float64(10+rng.Intn(31)) * scale),
				})
			case '$':
				amt := int(float64(30+rng.Intn(91)) * scale)
				if secret {
					amt *= 2 // the secret room pays double
				}
				out = append(out, pickup{
					ID: fmt.Sprintf("r%d-s%d", i, spots), Kind: kindLiens, Amount: amt,
					Pos: tileCentre(r, x, y),
				})
				spots++
			case 'C':
				n := 1 + rng.Intn(3)
				classic, grimm := 0, 0
				for range n {
					if rng.Intn(2) == 0 {
						classic++
					} else {
						grimm++
					}
				}
				// Grimm boxes merged into the classic ones: one pickup
				// carries both counts, in the same draw order as before.
				if classic+grimm > 0 {
					out = append(out, pickup{
						ID: fmt.Sprintf("r%d-c", i), Kind: kindBoxClassic, Amount: classic + grimm,
						Pos: tileCentre(r, x, y),
					})
				}
			case 'o':
				p := pickup{ID: fmt.Sprintf("r%d-o%d", i, offers), Pos: tileCentre(r, x, y)}
				offers++
				if rng.Float64() < 0.5 {
					p.Kind, p.Amount = kindLiens, 100+rng.Intn(351)
				} else {
					p.Kind, p.Amount = kindBoxClassic, 1+rng.Intn(3)
				}
				out = append(out, p)
			case '*':
				// The mine's crystal: one Dust, or two on the roll. It only
				// appears in dust templates, so the draw order here moves
				// no other room's loot.
				amt := 1
				if rng.Float64() < dungeons.DustDoubleChance {
					amt = 2
				}
				out = append(out, pickup{
					ID: fmt.Sprintf("r%d-d", i), Kind: kindDust, Amount: amt,
					Pos: tileCentre(r, x, y),
				})
			}
		}
	}
	if secret && rng.Float64() < rareBoxChance {
		out = append(out, pickup{
			ID: fmt.Sprintf("r%d-b", i), Kind: kindBoxRare, Amount: 1,
			Pos: vec{float64(dungeons.RoomW) * TileSize / 2, float64(dungeons.RoomH) * TileSize / 2},
		})
	}

	return out, drops
}

// take records a pickup as taken: it joins the run's Taken list, the
// progress is worth saving, and the client sees a pick event naming the
// amount.
func (r *Run) take(pk pickup) {
	r.taken = append(r.taken, models.DungeonPickup{ID: pk.ID, Kind: pk.Kind, Amount: pk.Amount})
	r.takenKey[pk.ID+"|"+pk.Kind] = true
	r.changed = true
	r.events = append(r.events, event{K: "pick", X: pk.Pos.X, Y: pk.Pos.Y, N: pk.Amount})
}

// stepPickups gives every standing player each pickup their circle reaches.
// Taking one Ambrosius offer removes the others for good.
func (r *Run) stepPickups() {
	if len(r.loot) == 0 {
		return
	}
	ps := r.alivePlayers()
	if len(ps) == 0 {
		return
	}
	var taken []pickup
	kept := r.loot[:0]
	for _, pk := range r.loot {
		reach := false
		for _, p := range ps {
			if p.Pos.dist(pk.Pos) <= playerRadius+pickupRadius {
				reach = true
				break
			}
		}
		if reach {
			taken = append(taken, pk)
		} else {
			kept = append(kept, pk)
		}
	}
	r.loot = kept
	for _, pk := range taken {
		r.take(pk)
		if isOffer(pk.ID) {
			rest := r.loot[:0]
			for _, other := range r.loot {
				if isOffer(other.ID) {
					continue // the declined offers vanish, never paid
				}
				rest = append(rest, other)
			}
			r.loot = rest
		}
	}
}

// Loot totals what has been taken so far: the Liens and the boxes per kind,
// what the HUD shows and the payout pays.
func (r *Run) Loot() (int, map[string]int) {
	liens := 0
	boxes := make(map[string]int)
	for _, p := range r.taken {
		if p.Kind == kindLiens {
			liens += p.Amount
			continue
		}
		boxes[p.Kind] += p.Amount
	}
	return liens, boxes
}

// openCracked opens room i's cracked wall toward d: the tile becomes a
// plain doorway, the secret room shows on the minimap, and the progress is
// worth saving. An already-open or uncracked wall is a no-op.
func (r *Run) openCracked(i int, d dungeons.Dir) {
	if !r.floor.Rooms[i].Cracked[d] || r.opened[openedKey(i, d)] {
		return
	}
	r.opened[openedKey(i, d)] = true
	if r.cur == i {
		c := dungeons.DoorCells[d]
		r.grid.Set(c[0], c[1], TileDoor)
	}
	if r.floor.Secret >= 0 {
		r.seen[r.floor.Secret] = true
	}
	r.changed = true
}

// crackedOpenToward reports whether the room next to the secret room i
// toward d has had its cracked wall toward i opened, so the secret's own
// cell there is a doorway the player can walk back out through.
func (r *Run) crackedOpenToward(i int, d dungeons.Dir) bool {
	nb := r.floor.Neighbor(i, d)
	return nb != nil && r.opened[openedKey(nb.Index, oppDir(d))]
}

// distToTile is how far p is from the tile (tx,ty)'s square.
func distToTile(p vec, tx, ty int) float64 {
	cx := math.Max(float64(tx)*TileSize, math.Min(p.X, float64(tx+1)*TileSize))
	cy := math.Max(float64(ty)*TileSize, math.Min(p.Y, float64(ty+1)*TileSize))
	return vec{cx - p.X, cy - p.Y}.len()
}

// openCrackedBy opens the current room's cracked wall the point p reaches
// within reach pixels.
func (r *Run) openCrackedBy(p vec, reach float64) {
	for d := dungeons.Dir(0); d < 4; d++ {
		if !r.floor.Rooms[r.cur].Cracked[d] || r.opened[openedKey(r.cur, d)] {
			continue
		}
		c := dungeons.DoorCells[d]
		if distToTile(p, c[0], c[1]) <= reach {
			r.openCracked(r.cur, d)
		}
	}
}

// openSlashes opens the cracked walls this step's melee arcs reached: the
// same reach and arc that hit a Grimm crack the wall behind it.
func (r *Run) openSlashes() {
	byID := make(map[int]*player, len(r.players))
	for _, p := range r.players {
		byID[p.ID] = p
	}
	for _, ev := range r.events {
		if ev.K != "slash" {
			continue
		}
		p := byID[ev.ID]
		if p == nil {
			continue
		}
		origin, face := vec{ev.X, ev.Y}, vec{ev.DX, ev.DY}
		for d := dungeons.Dir(0); d < 4; d++ {
			if !r.floor.Rooms[r.cur].Cracked[d] {
				continue
			}
			c := dungeons.DoorCells[d]
			if distToTile(origin, c[0], c[1]) > meleeRange+playerRadius {
				continue
			}
			to := tileCentre(r, c[0], c[1]).sub(origin)
			if face.angleTo(to) > meleeArc/2+math.Atan2(TileSize/2, math.Max(1, to.len())) {
				continue
			}
			r.openCracked(r.cur, d)
		}
	}
}

// wallShot is a player projectile whose path this step may end on a cracked
// wall; wallRoll is a roll or dash that may sweep into one.
type wallShot struct {
	pr   *projectile
	from vec
	life float64
}

type wallRoll struct {
	p    *player
	from vec
}

// beginWalls snapshots the shots and rolls before the combat steps.
func (r *Run) beginWalls() ([]wallShot, []wallRoll) {
	var shots []wallShot
	for _, pr := range r.projs {
		if !pr.Hostile {
			shots = append(shots, wallShot{pr: pr, from: pr.Pos, life: pr.Life})
		}
	}
	var rolls []wallRoll
	for _, p := range r.playersSorted() {
		if p.motion != nil && p.motion.invuln {
			rolls = append(rolls, wallRoll{p: p, from: p.Pos})
		}
	}
	return shots, rolls
}

// endWalls opens every cracked wall the step's stopped shots were blocked
// by and the step's rolls and dashes swept into.
func (r *Run) endWalls(dt float64, shots []wallShot, rolls []wallRoll) {
	live := make(map[*projectile]bool, len(r.projs))
	for _, pr := range r.projs {
		live[pr] = true
	}
	for _, s := range shots {
		if live[s.pr] {
			continue
		}
		// The shot was stopped somewhere along its step: walk the path it
		// flew until it was blocked.
		seg := s.pr.Vel.mul(math.Min(dt, s.life))
		steps := int(seg.len()/8) + 1
		for i := 0; i <= steps; i++ {
			r.openCrackedBy(s.from.add(seg.mul(float64(i)/float64(steps))), 8)
		}
	}
	for _, w := range rolls {
		seg := w.p.Pos.sub(w.from)
		steps := int(seg.len()/8) + 1
		for i := 0; i <= steps; i++ {
			// A rolled-into wall is touched by the player's circle, pushed
			// out a hair past its edge.
			r.openCrackedBy(w.from.add(seg.mul(float64(i)/float64(steps))), playerRadius+1)
		}
	}
}
