package pve

import (
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"testing"
)

// TestLiensReward: a win pays 30 + 5 × Grimm level Liens.
func TestLiensReward(t *testing.T) {
	tests := []struct {
		grimmLevel int64
		want       int64
	}{
		{1, 35},
		{10, 80},
		{20, 130},
	}
	for _, tt := range tests {
		if got := liens(tt.grimmLevel); got != tt.want {
			t.Errorf("liens(%d) = %d, want %d", tt.grimmLevel, got, tt.want)
		}
	}
}

// TestRewardCap: the daily cap blocks the 11th rewarded win, and the
// rewards shrink before it.
func TestRewardCap(t *testing.T) {
	if p := duels.RewardPercent(MaxRewardsPerDay, MaxRewardsPerDay); p != 0 {
		t.Errorf("a full counter must cap the reward, got %d%%", p)
	}
	if p := duels.RewardPercent(MaxRewardsPerDay-1, MaxRewardsPerDay); p == 0 {
		t.Error("a counter under the cap must not block the reward")
	}
	if p := duels.RewardPercent(0, MaxRewardsPerDay); p != 100 {
		t.Errorf("the first fight of the day must pay in full, got %d%%", p)
	}
}

// TestGrimmSnapshotShape checks the Grimm's snapshot: the rolled type and
// level, a middle IV and a rarity like a normal box roll, in [0, 5].
func TestGrimmSnapshotShape(t *testing.T) {
	snap := grimmSnapshot(seeded, "beowolf", 7)
	if snap.CardType != "beowolf" || snap.Level != 7 || snap.IV != 50 {
		t.Fatalf("snapshot = %+v, want beowolf at level 7 with IV 50", snap)
	}
	if snap.Rarity < 0 || snap.Rarity > 5 {
		t.Fatalf("rarity = %d, want in [0, 5]", snap.Rarity)
	}
}
