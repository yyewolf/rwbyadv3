package roleplay

import (
	"errors"
	"testing"

	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestChooseCard pins which card /rp speaks as: an explicit id when it is
// one of the player's own cards, otherwise the selected card, otherwise an
// error.
func TestChooseCard(t *testing.T) {
	own := models.Card{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), CardType: "ruby", Level: 12}
	other := models.Card{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), CardType: "weiss", Level: 3}
	selected := models.Card{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), CardType: "yang", Level: 5}
	foreign := uuid.MustParse("00000000-0000-0000-0000-000000000004")

	withSelection := &models.Player{
		ID:             "42",
		Cards:          []models.Card{own, other},
		SelectedCard:   &selected,
		SelectedCardID: &selected.ID,
	}
	withoutSelection := &models.Player{
		ID:    "42",
		Cards: []models.Card{own, other},
	}

	tests := []struct {
		name    string
		player  *models.Player
		cardID  string
		want    *models.Card
		wantErr error
	}{
		{
			name:   "explicit own card",
			player: withSelection,
			cardID: own.ID.String(),
			want:   &own,
		},
		{
			name:    "explicit foreign card",
			player:  withSelection,
			cardID:  foreign.String(),
			wantErr: errNotYourCard,
		},
		{
			name:    "explicit id that is not a card id at all",
			player:  withSelection,
			cardID:  "nope",
			wantErr: errNotYourCard,
		},
		{
			name:   "no card named falls back to the selected card",
			player: withSelection,
			cardID: "",
			want:   &selected,
		},
		{
			name:    "no card named and nothing selected",
			player:  withoutSelection,
			cardID:  "",
			wantErr: errNoSelectedCard,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := chooseCard(tt.player, tt.cardID)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ID != tt.want.ID {
				t.Errorf("got card %s, want %s", got.ID, tt.want.ID)
			}
		})
	}
}
