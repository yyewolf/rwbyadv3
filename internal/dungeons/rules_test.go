package dungeons

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

// TestRulebook pins the dungeon floors and payout: the run constants, every
// room template, what a run pays, and the floors the generator builds —
// a few drawn in full, and the spread of shapes over many seeds.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Runs")
	b.Rule("dungeons per reset", models.MaxDungeons)
	b.Rule("an idle run is abandoned after", AbandonIdleAfter)
	b.Rule("win bonus liens", BonusLiens)
	b.Rule("card XP per cleared room", CardXPRoom)
	b.Rule("floor version", FloorVersion)
	b.Rule("dust room chance", DustRoomChance)
	b.Rule("dust double chance", DustDoubleChance)
	b.Rule("room size", fmt.Sprintf("%dx%d", RoomW, RoomH))
	b.Rule("template legend", legend)

	b.Section("Payout of 301 Ⱡ, 2 dust, 3 classic, 1 grimm, 1 rare box")
	taken := []models.DungeonPickup{
		{ID: "a", Kind: "liens", Amount: 301},
		{ID: "b", Kind: "box:classic", Amount: 3},
		{ID: "c", Kind: "box:classic_grimm", Amount: 1},
		{ID: "d", Kind: "box:rare", Amount: 1},
		{ID: "e", Kind: "box:unknown", Amount: 9},
		{ID: "f", Kind: pickupKindDust, Amount: 2},
	}
	for _, won := range []bool{true, false} {
		r := Payout(taken, won)
		b.Rule(fmt.Sprint("won ", won), fmt.Sprintf("%d Ⱡ, %d ✨ Dust, boxes %s", r.Liens, r.Dust, boxes(r.Boxes)))
	}

	b.Section("Room templates")
	for _, room := range Rooms() {
		b.Linef("%s roles=%v difficulty=%d since=%d", room.Name, room.Roles, room.Difficulty, room.Since)
		for _, row := range room.Rows {
			b.Linef("  %s", row)
		}
	}

	b.Section("Floors of seeds 1..5")
	for seed := int64(1); seed <= 5; seed++ {
		drawFloor(b, Generate(seed))
	}

	const n = 2000
	b.Section(fmt.Sprintf("Floors over seeds 1..%d", n))
	sizes := map[string]int{}
	roles := map[string]int{}
	secret, bossDepth := 0, 0
	for seed := int64(1); seed <= n; seed++ {
		f := Generate(seed)
		sizes[fmt.Sprint(len(f.Rooms))]++
		if f.Secret >= 0 {
			secret++
		}
		bossDepth += f.Rooms[f.Boss].Depth
		for _, r := range f.Rooms {
			roles[string(r.Role)]++
		}
	}
	b.Rule("rooms per floor (count of floors)", sizes)
	b.Rule("rooms per role (all floors)", roles)
	b.Rule("floors with a secret room", secret)
	b.Rule("mean boss depth ×100", bossDepth*100/n)

	// The mine pass: the first seed that rolls one, drawn in full, then the
	// rate over many seeds. Version 1 floors never run the pass, so the
	// sections above stay exactly as they were.
	b.Section("A floor with a dust mine (version 2)")
	mineSeed := int64(-1)
	for seed := int64(1); seed <= 1000; seed++ {
		if GenerateVersion(seed, 2).Dust >= 0 {
			mineSeed = seed
			break
		}
	}
	if mineSeed < 0 {
		t.Fatal("no floor of seeds 1..1000 rolls a dust mine")
	}
	drawFloor(b, GenerateVersion(mineSeed, 2))

	b.Section(fmt.Sprintf("Dust mines over seeds 1..%d", n))
	mines := 0
	for seed := int64(1); seed <= n; seed++ {
		if GenerateVersion(seed, 2).Dust >= 0 {
			mines++
		}
	}
	b.Rule("floors with a dust mine", mines)
	b.Rule("mine rate ×1000", mines*1000/n)

	b.Section("Floors of seeds 1..3 (version 3)")
	for seed := int64(1); seed <= 3; seed++ {
		drawFloor(b, GenerateVersion(seed, 3))
	}

	b.Section("Dungeon refill window by mode")
	for _, m := range []values.Mode{values.Prod, values.Preprod, values.Dev} {
		b.Rule(string(m), ResetWindow(m))
	}

	rulebook.Check(t, "rules", b)
}

func boxes(m map[models.LootBoxType]int) string {
	out := map[string]int{}
	for k, v := range m {
		out[string(k)] = v
	}
	return rulebook.Format(out)
}

// roleMark is a role's mark on a drawn floor.
var roleMark = map[Role]string{
	RoleStart: "@", RoleFight: "F", RoleTreasure: "T", RoleAmbrosius: "A", RoleBoss: "B", RoleSecret: "?", RoleDust: "D",
}

// drawFloor draws a floor on its grid: each room by its index and role's
// mark, then each room's template, doors, cracks, depth and seed.
func drawFloor(b *rulebook.Book, f *Floor) {
	minX, minY, maxX, maxY := 0, 0, 0, 0
	for _, r := range f.Rooms {
		minX, minY = min(minX, r.Pos.X), min(minY, r.Pos.Y)
		maxX, maxY = max(maxX, r.Pos.X), max(maxY, r.Pos.Y)
	}
	b.Linef("seed %d: %d rooms, boss %d, secret %d", f.Seed, len(f.Rooms), f.Boss, f.Secret)
	for y := minY; y <= maxY; y++ {
		var sb strings.Builder
		for x := minX; x <= maxX; x++ {
			if r := f.At(Pos{x, y}); r != nil {
				fmt.Fprintf(&sb, "%2d%s ", r.Index, roleMark[r.Role])
			} else {
				sb.WriteString(" .  ")
			}
		}
		b.Linef("  %s", strings.TrimRight(sb.String(), " "))
	}
	rooms := append([]*FloorRoom(nil), f.Rooms...)
	sort.Slice(rooms, func(i, j int) bool { return rooms[i].Index < rooms[j].Index })
	for _, r := range rooms {
		b.Linef("  room %d %s %s doors=%v cracked=%v depth=%d seed=%d", r.Index, r.Role, r.Template.Name, r.Doors, r.Cracked, r.Depth, r.Seed)
	}
}
