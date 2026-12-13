package dungeons

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// winPickups is a run's loot as Task 7 records it: three Liens pickups,
// one classic box, three classic grimm boxes and a rare one.
var winPickups = []models.DungeonPickup{
	{ID: "r1-k0", Kind: "liens", Amount: 101},
	{ID: "r2-k0", Kind: "liens", Amount: 50},
	{ID: "r3-k0", Kind: "liens", Amount: 0},
	{ID: "r1-c", Kind: "box:classic", Amount: 1},
	{ID: "r2-c", Kind: "box:classic_grimm", Amount: 3},
	{ID: "r4-s0", Kind: "box:rare", Amount: 2},
}

// TestPayoutWin: a won run pays every pickup, plus the completion bonus in
// Liens and one classic box.
func TestPayoutWin(t *testing.T) {
	r := Payout(winPickups, true)

	if !r.Won {
		t.Fatal("Won = false, want true")
	}
	if want := int64(151 + BonusLiens); r.Liens != want {
		t.Fatalf("Liens = %d, want %d", r.Liens, want)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 2 {
		t.Fatalf("classic boxes = %d, want 2: the taken one plus the bonus", got)
	}
	if got := r.Boxes[models.LootBoxClassicGrimm]; got != 3 {
		t.Fatalf("classic grimm boxes = %d, want 3", got)
	}
	if got := r.Boxes[models.LootBoxRare]; got != 2 {
		t.Fatalf("rare boxes = %d, want 2", got)
	}
}

// TestPayoutWinEmpty: a won run with nothing taken still pays the bonus.
func TestPayoutWinEmpty(t *testing.T) {
	r := Payout(nil, true)

	if r.Liens != BonusLiens {
		t.Fatalf("Liens = %d, want %d", r.Liens, BonusLiens)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 1 {
		t.Fatalf("classic boxes = %d, want 1", got)
	}
	if got := r.Boxes[models.LootBoxClassicGrimm]; got != 0 {
		t.Fatalf("classic grimm boxes = %d, want 0", got)
	}
}

// TestPayoutLossHalvesRoundingDown: a knockout pays half of each kind,
// rounded down, and no bonus: 151 Liens → 75, 1 classic box → 0,
// 3 classic grimm boxes → 1.
func TestPayoutLossHalvesRoundingDown(t *testing.T) {
	r := Payout(winPickups, false)

	if r.Won {
		t.Fatal("Won = true, want false")
	}
	if r.Liens != 75 {
		t.Fatalf("Liens = %d, want 75", r.Liens)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 0 {
		t.Fatalf("classic boxes = %d, want 0: half a box is lost", got)
	}
	if got := r.Boxes[models.LootBoxClassicGrimm]; got != 1 {
		t.Fatalf("classic grimm boxes = %d, want 1", got)
	}
	if got := r.Boxes[models.LootBoxRare]; got != 1 {
		t.Fatalf("rare boxes = %d, want 1", got)
	}
}
