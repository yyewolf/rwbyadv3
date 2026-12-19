package dungeons

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// winPickups is a run's loot as it was recorded before the box tiers
// merged: three Liens pickups, one classic box, three classic grimm boxes
// and a rare one. The legacy grimm kind still maps to classic.
var winPickups = []models.DungeonPickup{
	{ID: "r1-k0", Kind: "liens", Amount: 101},
	{ID: "r2-k0", Kind: "liens", Amount: 50},
	{ID: "r3-k0", Kind: "liens", Amount: 0},
	{ID: "r1-c", Kind: "box:classic", Amount: 1},
	{ID: "r2-c", Kind: "box:classic_grimm", Amount: 3},
	{ID: "r4-s0", Kind: "box:rare", Amount: 2},
}

// TestPayoutWin: a won run pays every pickup, plus the completion bonus in
// Liens and one classic box. The legacy grimm kind pays as classic.
func TestPayoutWin(t *testing.T) {
	r := Payout(winPickups, true)

	if !r.Won {
		t.Fatal("Won = false, want true")
	}
	if want := int64(151 + BonusLiens); r.Liens != want {
		t.Fatalf("Liens = %d, want %d", r.Liens, want)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 5 {
		t.Fatalf("classic boxes = %d, want 5: the taken one, the grimm three and the bonus", got)
	}
	if got := r.Boxes[models.LootBoxRare]; got != 2 {
		t.Fatalf("rare boxes = %d, want 2", got)
	}
}

// TestPayoutDustWon: a won run pays the Dust it took, on top of the rest.
func TestPayoutDustWon(t *testing.T) {
	taken := []models.DungeonPickup{
		{ID: "r1-s0", Kind: "liens", Amount: 301},
		{ID: "r2-d", Kind: "dust", Amount: 2},
	}
	r := Payout(taken, true)

	if r.Dust != 2 {
		t.Fatalf("Dust = %d, want 2", r.Dust)
	}
	if r.Liens != 301+BonusLiens {
		t.Fatalf("Liens = %d, want %d", r.Liens, 301+BonusLiens)
	}
}

// TestPayoutDustLost: a knockout pays no Dust at all — the crystal is lost
// with the run — while the Liens keep their half.
func TestPayoutDustLost(t *testing.T) {
	taken := []models.DungeonPickup{
		{ID: "r1-s0", Kind: "liens", Amount: 301},
		{ID: "r2-d", Kind: "dust", Amount: 2},
	}
	r := Payout(taken, false)

	if r.Dust != 0 {
		t.Fatalf("Dust = %d, want 0: a lost run never pays Dust", r.Dust)
	}
	if r.Liens != 150 {
		t.Fatalf("Liens = %d, want 150", r.Liens)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 0 {
		t.Fatalf("classic boxes = %d, want 0", got)
	}
}

// TestPayoutLegacyGrimmKind: runs saved before the tiers merged record
// box:classic_grimm pickups, and those still pay as classic boxes.
func TestPayoutLegacyGrimmKind(t *testing.T) {
	r := Payout([]models.DungeonPickup{{ID: "r1-c", Kind: "box:classic_grimm", Amount: 2}}, true)

	if got := r.Boxes[models.LootBoxClassic]; got != 3 {
		t.Fatalf("classic boxes = %d, want 3: the two taken plus the win bonus", got)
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
}

// TestPayoutLossHalvesRoundingDown: a knockout pays half of each kind,
// rounded down, and no bonus: 151 Liens → 75, 4 classic boxes → 2,
// 2 rare boxes → 1.
func TestPayoutLossHalvesRoundingDown(t *testing.T) {
	r := Payout(winPickups, false)

	if r.Won {
		t.Fatal("Won = true, want false")
	}
	if r.Liens != 75 {
		t.Fatalf("Liens = %d, want 75", r.Liens)
	}
	if got := r.Boxes[models.LootBoxClassic]; got != 2 {
		t.Fatalf("classic boxes = %d, want 2: half of four", got)
	}
	if got := r.Boxes[models.LootBoxRare]; got != 1 {
		t.Fatalf("rare boxes = %d, want 1", got)
	}
}
