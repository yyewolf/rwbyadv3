package missions

import (
	"math/rand"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestRollRewards pins what an expedition pays. Every case seeds a fresh
// rand.Rand, so the box, failure and liens rolls are deterministic.
func TestRollRewards(t *testing.T) {
	tests := []struct {
		name      string
		seed      int64
		kind      models.ExpeditionKind
		cardXP    int64
		cardLevel int64
		boxesLeft int64

		want Rewards
	}{
		{
			name:      "mission pays xp and liens, no box",
			seed:      1,
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 10,
			boxesLeft: 10,
			want:      Rewards{CardXP: 100, Liens: 270},
		},
		{
			name:      "mission drops a classic box",
			seed:      6,
			kind:      models.ExpeditionMission,
			cardXP:    100,
			cardLevel: 5,
			boxesLeft: 10,
			want:      Rewards{CardXP: 100, Liens: 214, ClassicBoxes: 1},
		},
		{
			name:      "mission box does not fit the backpack",
			seed:      6,
			kind:      models.ExpeditionMission,
			cardXP:    200,
			cardLevel: 5,
			boxesLeft: 0,
			want:      Rewards{CardXP: 200, Liens: 214, BoxesDropped: true},
		},
		{
			name:      "hunt pays triple, no boxes",
			seed:      5,
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 639},
		},
		{
			name:      "hunt drops a classic and a rare box",
			seed:      54,
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 627, ClassicBoxes: 1, RareBoxes: 1},
		},
		{
			name:      "hunt rare box does not fit the backpack",
			seed:      54,
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 1,
			want:      Rewards{CardXP: 300, Liens: 627, ClassicBoxes: 1, BoxesDropped: true},
		},
		{
			name:      "hunt drops only a rare box",
			seed:      118,
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 1,
			boxesLeft: 10,
			want:      Rewards{CardXP: 300, Liens: 501, RareBoxes: 1},
		},
		{
			name:      "hunt fails: half the xp, nothing else",
			seed:      3,
			kind:      models.ExpeditionHunt,
			cardXP:    100,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 150, Failed: true},
		},
		{
			name:      "hunt failure xp rounds down",
			seed:      3,
			kind:      models.ExpeditionHunt,
			cardXP:    101,
			cardLevel: 7,
			boxesLeft: 10,
			want:      Rewards{CardXP: 151, Failed: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rollRewards(rand.New(rand.NewSource(tt.seed)), tt.kind, tt.cardXP, tt.cardLevel, tt.boxesLeft)
			if got != tt.want {
				t.Errorf("rollRewards(%d, %s, xp %d, level %d, boxes %d) = %+v, want %+v",
					tt.seed, tt.kind, tt.cardXP, tt.cardLevel, tt.boxesLeft, got, tt.want)
			}
		})
	}
}
