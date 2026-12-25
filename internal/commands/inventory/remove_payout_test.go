package inventory

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestPayout(t *testing.T) {
	tests := []struct {
		name string
		card models.Card
		want int64
	}{
		{name: "level 0 common", card: models.Card{}, want: 50},
		{name: "level 1 common", card: models.Card{Level: 1}, want: 60},
		{
			name: "level 12 rare",
			card: models.Card{Level: 12, Rarity: 2},
			want: 50 + 10*12 + 25*2,
		},
		{
			name: "level 100 legendary",
			card: models.Card{Level: 100, Rarity: 4},
			want: 50 + 10*100 + 25*4,
		},
		{
			name: "buffs do not pay",
			card: models.Card{Level: 10, Rarity: 3, Buffs: 5},
			want: 50 + 10*10 + 25*3,
		},
		{
			name: "level 0 collector",
			card: models.Card{Rarity: 5},
			want: 50 + 25*5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card := tt.card
			if got := Payout(&card); got != tt.want {
				t.Fatalf("Payout(%+v) = %d, want %d", card, got, tt.want)
			}
		})
	}
}
