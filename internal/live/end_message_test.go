package live

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// TestDungeonEndMessageDust pins the end screen's dust fields: a won run
// keeps its crystal, a lost one keeps nothing and reports it as lost, and
// the practice fallback reads the same from the run's taken pickups.
func TestDungeonEndMessageDust(t *testing.T) {
	r, idx := newRunInDustRoom(t)
	for _, e := range r.enemies {
		r.hitEnemy(r.players["p"], e, 1e9)
	}
	pk := mustPickup(t, r, fmt.Sprintf("r%d-d", idx))
	takePickup(t, r, pk)
	rm := &room{dungeon: &dungeonRuntime{run: r}}

	var m struct {
		Dust     int `json:"dust"`
		DustLost int `json:"dustLost"`
	}
	read := func(b []byte) {
		t.Helper()
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("end message %s: %v", b, err)
		}
	}

	// A won practice run keeps the crystal it took.
	read(rm.dungeonEndMessage(true, nil))
	if m.Dust != pk.Amount || m.DustLost != 0 {
		t.Errorf("won practice: dust %d lost %d, want %d/0", m.Dust, m.DustLost, pk.Amount)
	}
	// A lost one keeps nothing and says what was lost instead.
	read(rm.dungeonEndMessage(false, nil))
	if m.Dust != 0 || m.DustLost != pk.Amount {
		t.Errorf("lost practice: dust %d lost %d, want 0/%d", m.Dust, m.DustLost, pk.Amount)
	}
	// A real run's kept dust is the payout's.
	read(rm.dungeonEndMessage(true, &dungeons.Reward{Dust: int64(pk.Amount)}))
	if m.Dust != pk.Amount || m.DustLost != 0 {
		t.Errorf("won run: dust %d lost %d, want %d/0", m.Dust, m.DustLost, pk.Amount)
	}
	// A lost real run's payout already pays no dust; the screen reports the
	// taken crystal as lost.
	read(rm.dungeonEndMessage(false, &dungeons.Reward{}))
	if m.Dust != 0 || m.DustLost != pk.Amount {
		t.Errorf("lost run: dust %d lost %d, want 0/%d", m.Dust, m.DustLost, pk.Amount)
	}
}
