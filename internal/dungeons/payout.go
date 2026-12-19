package dungeons

import (
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// BonusLiens is the completion bonus a won run adds on top of the loot.
const BonusLiens = 500

// CardXPRoom is the card XP a run pays per room cleared, through the same
// helper the arena pays its share XP with.
const CardXPRoom = 20

// pickupKindLiens is the kind of a Liens pickup in a run's Taken list.
const pickupKindLiens = "liens"

// pickupKindDust is the kind of a Dust crystal pickup in a run's Taken
// list, the one the mine rooms hold.
const pickupKindDust = "dust"

// Reward is what a run pays out: Liens, loot boxes per type, the Dust
// crystals it kept, and whether the run was won.
type Reward struct {
	Liens int64
	Boxes map[models.LootBoxType]int
	Dust  int64
	Won   bool
}

// boxKind maps a box pickup kind to the loot box it grants. The legacy
// grimm kind still maps to classic, for runs saved before the tiers
// merged.
func boxKind(kind string) (models.LootBoxType, bool) {
	switch kind {
	case "box:classic", "box:classic_grimm":
		return models.LootBoxClassic, true
	case "box:rare":
		return models.LootBoxRare, true
	}

	return "", false
}

// Payout turns a run's taken pickups into what it pays. A won run pays
// every kind in full, plus the completion bonus in Liens and one classic
// box. A knockout pays half of each kind, rounded down — a lone box is lost
// — no bonus, and no Dust at all: the crystal is a reason to finish the
// run.
func Payout(taken []models.DungeonPickup, won bool) Reward {
	r := Reward{Boxes: make(map[models.LootBoxType]int), Won: won}

	for _, p := range taken {
		if p.Kind == pickupKindLiens {
			r.Liens += int64(p.Amount)
			continue
		}
		if p.Kind == pickupKindDust {
			r.Dust += int64(p.Amount)
			continue
		}
		if kind, ok := boxKind(p.Kind); ok {
			r.Boxes[kind] += p.Amount
		}
	}

	if won {
		r.Liens += BonusLiens
		r.Boxes[models.LootBoxClassic]++
		return r
	}

	r.Liens /= 2
	r.Dust = 0
	for kind, n := range r.Boxes {
		r.Boxes[kind] = n / 2
	}

	return r
}
