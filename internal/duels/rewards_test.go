package duels

import (
	"strings"
	"testing"
)

func TestRewardsLines(t *testing.T) {
	tests := []struct {
		name     string
		rewards  Rewards
		contains []string
	}{
		{
			name: "full rewards",
			rewards: Rewards{
				WinnerCardXP: 120, LoserCardXP: 60,
				WinnerPlayerXP: 35, WinnerLiens: 150,
			},
			contains: []string{"**120**", "**60**", "**35**", "**150**"},
		},
		{
			name:     "both capped",
			rewards:  Rewards{WinnerCapped: true, LoserCapped: true},
			contains: []string{"cap"},
		},
		{
			name:     "winner capped only",
			rewards:  Rewards{WinnerCapped: true, LoserCardXP: 60},
			contains: []string{"Winner: daily reward cap reached", "Loser card"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := tt.rewards.Lines()
			joined := strings.Join(lines, "\n")
			for _, want := range tt.contains {
				if !strings.Contains(joined, want) {
					t.Errorf("lines %q miss %q", joined, want)
				}
			}
		})
	}
}
