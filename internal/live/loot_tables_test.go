package live

import (
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// TestRoomLootRanges rolls rooms from their marker tables: every kill drop
// and pickup stays in its table's range.
func TestRoomLootRanges(t *testing.T) {
	loadCards(t)
	for seed := int64(1); seed <= 200; seed++ {
		floor := dungeons.GenerateVersion(seed, dungeons.FloorVersion)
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
}
