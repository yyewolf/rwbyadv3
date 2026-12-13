package pve

import (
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

// TestRewardCap: the daily cap blocks the 11th rewarded win.
func TestRewardCap(t *testing.T) {
	if !capped(MaxRewardsPerDay, MaxRewardsPerDay) {
		t.Error("a full counter must cap the reward")
	}
	if capped(MaxRewardsPerDay-1, MaxRewardsPerDay) {
		t.Error("a counter under the cap must not block the reward")
	}
	if capped(0, MaxRewardsPerDay) {
		t.Error("an empty counter must not block the reward")
	}
}

// TestGrimmSnapshotShape checks the Grimm's snapshot: the rolled type and
// level, a middle IV and a rarity like a normal box roll, in [0, 5].
func TestGrimmSnapshotShape(t *testing.T) {
	snap := grimmSnapshot("beowolf", 7)
	if snap.CardType != "beowolf" || snap.Level != 7 || snap.IV != 50 {
		t.Fatalf("snapshot = %+v, want beowolf at level 7 with IV 50", snap)
	}
	if snap.Rarity < 0 || snap.Rarity > 5 {
		t.Fatalf("rarity = %d, want in [0, 5]", snap.Rarity)
	}
}
