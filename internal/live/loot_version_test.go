package live

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// lootFixture renders every room's pickups and kill drops for seeds 1..50
// at one floor version: ids, kinds, amounts and positions.
func lootFixture(t *testing.T, version int) string {
	t.Helper()
	var b strings.Builder
	for seed := int64(1); seed <= 50; seed++ {
		floor := dungeons.GenerateVersion(seed, version)
		r := NewRun(fighter("p", "ruby"), floor, nil)
		for i := range floor.Rooms {
			pickups, drops := r.roomLoot(i)
			for _, p := range pickups {
				fmt.Fprintf(&b, "%d %d %s %s %d %.1f,%.1f\n", seed, i, p.ID, p.Kind, p.Amount, p.Pos.X, p.Pos.Y)
			}
			for _, d := range drops {
				fmt.Fprintf(&b, "%d %d %s %d\n", seed, i, d.id, d.amt)
			}
		}
	}
	return b.String()
}

// TestV3LootUnchanged pins the loot of floors built before version 4: a
// run started on them rebuilds its rooms from the seed, so its pickups must
// stay exactly what the player saw. The golden was captured before loot
// moved onto lootkit.
func TestV3LootUnchanged(t *testing.T) {
	loadCards(t)
	var b strings.Builder
	for version := 1; version <= 3; version++ {
		fmt.Fprintf(&b, "## version %d\n%s", version, lootFixture(t, version))
	}
	rulebook.CheckString(t, "loot_v3", b.String())
}

// TestV4LootRanges rolls version 4 rooms from their lootkit tables: every
// pickup stays in its table's range, and the loot differs from version 3
// on the same layouts, so the new tables are the ones rolling.
func TestV4LootRanges(t *testing.T) {
	loadCards(t)
	for seed := int64(1); seed <= 200; seed++ {
		floor := dungeons.GenerateVersion(seed, 4)
		r := NewRun(fighter("p", "ruby"), floor, nil)
		for i, fr := range floor.Rooms {
			scale := lootScale(fr.Template.Difficulty)
			pickups, drops := r.roomLoot(i)
			for _, d := range drops {
				if lo, hi := int(10*scale), int(40*scale); d.amt < lo || d.amt > hi {
					t.Errorf("seed %d room %d kill drop %d, want %d..%d", seed, i, d.amt, lo, hi)
				}
			}
			for _, p := range pickups {
				lo, hi := 1, 1
				switch {
				case strings.Contains(p.ID, "-s"):
					lo, hi = int(30*scale), 2*int(120*scale)
				case strings.HasSuffix(p.ID, "-c"):
					lo, hi = 1, 3
				case strings.Contains(p.ID, "-o") && p.Kind == kindLiens:
					lo, hi = 100, 450
				case strings.Contains(p.ID, "-o"):
					lo, hi = 1, 3
				case strings.HasSuffix(p.ID, "-d"):
					lo, hi = 1, 2
				}
				if p.Amount < lo || p.Amount > hi {
					t.Errorf("seed %d room %d pickup %s %s = %d, want %d..%d", seed, i, p.ID, p.Kind, p.Amount, lo, hi)
				}
			}
		}
	}
	if lootFixture(t, 4) == lootFixture(t, 3) {
		t.Error("version 4 rolls the same loot as version 3")
	}
}
