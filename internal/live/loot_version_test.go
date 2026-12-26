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
