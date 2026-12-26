package dungeons

import (
	"fmt"
	"hash/fnv"
	"testing"
)

// TestShippedFloorsFrozen fingerprints 500 floors of every version that has
// shipped. A run in progress rebuilds its floor from its seed and version, so
// adding or editing a room must never move these. When it does, the room is
// missing its `since:` header or a shipped template was edited.
func TestShippedFloorsFrozen(t *testing.T) {
	for version, want := range map[int]uint64{
		1: 0x1239622387c5cb10,
		2: 0xff2f1a1bd7b4415f,
		3: 0x7eaf7e47f7d01cdf,
		// Version 4 changed the rooms' loot only, not the layout.
		4: 0x7eaf7e47f7d01cdf,
	} {
		h := fnv.New64a()
		for seed := int64(1); seed <= 500; seed++ {
			f := GenerateVersion(seed, version)
			fmt.Fprintln(h, seed, f.Boss, f.Secret, f.Dust)
			for _, r := range f.Rooms {
				fmt.Fprintln(h, r.Pos, r.Role, r.Template.Name, r.Template.Difficulty, r.Template.Rows, r.Doors, r.Cracked, r.Depth, r.Seed)
			}
		}
		if got := h.Sum64(); got != want {
			t.Errorf("version %d floors changed: fingerprint %#x, want %#x", version, got, want)
		}
	}
}

// TestFloorRecordsVersion: a floor knows the version that built it, so a
// run's rooms roll the loot of that version.
func TestFloorRecordsVersion(t *testing.T) {
	if got := Generate(1).Version; got != 1 {
		t.Errorf("Generate(1).Version = %d, want 1", got)
	}
	if got := GenerateVersion(1, 0).Version; got != 1 {
		t.Errorf("GenerateVersion(1, 0).Version = %d, want 1", got)
	}
	if got := GenerateVersion(1, FloorVersion).Version; got != FloorVersion {
		t.Errorf("GenerateVersion(1, FloorVersion).Version = %d, want %d", got, FloorVersion)
	}
}
