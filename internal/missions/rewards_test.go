package missions

import (
	"testing"

	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestRollRewards pins what an expedition pays. Every case scripts its
// rolls in table order: a mission rolls its Liens then its box chance; a
// hunt rolls failure or success first, then Liens, classic and rare box.
// Liens are 80 + floor(f * 121) + 10 per card level, tripled on a hunt.
func TestRollRewards(t *testing.T) {
	tests := []struct {
		name      string
		rolls     []float64
		kind      models.ExpeditionKind
		cardXP    int64
		cardLevel int64

		want Rewards
	}{
		{
			name:      "mission pays xp and liens, no box",
			rolls:     []float64{0.5, 0.5}, // 80 + 60 + 100 Liens, no box
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 10,
			want:      Rewards{CardXP: 100, Liens: 240},
		},
		{
			name:      "mission drops a classic box",
			rolls:     []float64{0.5, 0.05}, // 80 + 60 + 50 Liens, a classic box
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 5,
			want:      Rewards{CardXP: 100, Liens: 190, ClassicBoxes: 1},
		},
		{
			name:      "hunt pays triple, no boxes",
			rolls:     []float64{0.5, 0.5, 0.9, 0.9}, // success, (80 + 60 + 70) * 3 Liens
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			want:      Rewards{CardXP: 300, Liens: 630},
		},
		{
			name:      "hunt drops a classic and a rare box",
			rolls:     []float64{0.5, 0.5, 0.1, 0.01}, // success, (80 + 60 + 10) * 3 Liens, both boxes
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			want:      Rewards{CardXP: 300, Liens: 450, ClassicBoxes: 1, RareBoxes: 1},
		},
		{
			name:      "hunt drops only a rare box",
			rolls:     []float64{0.5, 0.5, 0.9, 0.01}, // success, only the rare box
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			want:      Rewards{CardXP: 300, Liens: 450, RareBoxes: 1},
		},
		{
			name:      "hunt fails: half the xp, nothing else",
			rolls:     []float64{0.05}, // the failure branch
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			want:      Rewards{CardXP: 150, Failed: true},
		},
		{
			name:      "hunt failure xp rounds down",
			rolls:     []float64{0.05},
			kind:      models.ExpeditionHunt,
			cardXP:    101,
			cardLevel: 7,
			want:      Rewards{CardXP: 151, Failed: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rollRewards(lootkittest.At(tt.rolls...), tt.kind, tt.cardXP, tt.cardLevel)
			if got != tt.want {
				t.Errorf("rollRewards(%v, %s, xp %d, level %d) = %+v, want %+v",
					tt.rolls, tt.kind, tt.cardXP, tt.cardLevel, got, tt.want)
			}
		})
	}
}
