package missions

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dice/dicetest"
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
		boxesLeft int64

		want Rewards
	}{
		{
			name:      "mission pays xp and liens, no box",
			rolls:     []float64{0.5, 0.5}, // 80 + 60 + 100 Liens, no box
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 10,
			boxesLeft: 10,
			want:      Rewards{CardXP: 100, Liens: 240},
		},
		{
			name:      "mission drops a classic box",
			rolls:     []float64{0.5, 0.05}, // 80 + 60 + 50 Liens, a classic box
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 5,
			boxesLeft: 10,
			want:      Rewards{CardXP: 100, Liens: 190, ClassicBoxes: 1},
		},
		{
			name:      "mission box does not fit the backpack",
			rolls:     []float64{0.5, 0.05},
			kind:      models.ExpeditionMission,
			cardXP:    200,
			cardLevel: 5,
			boxesLeft: 0,
			want:      Rewards{CardXP: 200, Liens: 190, BoxesDropped: true},
		},
		{
			name:      "hunt pays triple, no boxes",
			rolls:     []float64{0.5, 0.5, 0.9, 0.9}, // success, (80 + 60 + 70) * 3 Liens
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 630},
		},
		{
			name:      "hunt drops a classic and a rare box",
			rolls:     []float64{0.5, 0.5, 0.1, 0.01}, // success, (80 + 60 + 10) * 3 Liens, both boxes
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 450, ClassicBoxes: 1, RareBoxes: 1},
		},
		{
			name:      "hunt rare box does not fit the backpack",
			rolls:     []float64{0.5, 0.5, 0.1, 0.01},
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 1,
			want:      Rewards{CardXP: 300, Liens: 450, ClassicBoxes: 1, BoxesDropped: true},
		},
		{
			name:      "hunt drops only a rare box",
			rolls:     []float64{0.5, 0.5, 0.9, 0.01}, // success, only the rare box
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 450, RareBoxes: 1},
		},
		{
			name:      "hunt fails: half the xp, nothing else",
			rolls:     []float64{0.05}, // the failure branch
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 150, Failed: true},
		},
		{
			name:      "hunt failure xp rounds down",
			rolls:     []float64{0.05},
			kind:      models.ExpeditionHunt,
			cardXP:    101,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 151, Failed: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rollRewards(dicetest.At(tt.rolls...), tt.kind, tt.cardXP, tt.cardLevel, tt.boxesLeft)
			if got != tt.want {
				t.Errorf("rollRewards(%v, %s, xp %d, level %d, boxes %d) = %+v, want %+v",
					tt.rolls, tt.kind, tt.cardXP, tt.cardLevel, tt.boxesLeft, got, tt.want)
			}
		})
	}
}
