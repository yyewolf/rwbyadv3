package admin

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestBoxTypeValid(t *testing.T) {
	cases := []struct {
		boxType models.LootBoxType
		want    bool
	}{
		{models.LootBoxClassic, true},
		{models.LootBoxRare, true},
		{models.LootBoxSpecial, true},
		{models.LootBoxLimited, true},
		{"", false},
		{"mythic", false},
	}

	for _, tc := range cases {
		if got := boxTypeValid(tc.boxType); got != tc.want {
			t.Errorf("boxTypeValid(%q) = %v, want %v", tc.boxType, got, tc.want)
		}
	}
}

func TestCardModeFor(t *testing.T) {
	cases := []struct {
		boxType models.LootBoxType
		want    cardMode
	}{
		{models.LootBoxClassic, cardNone},
		{models.LootBoxRare, cardNone},
		{models.LootBoxSpecial, cardRequired},
		{models.LootBoxLimited, cardOptional},
		{"mythic", cardNone},
	}

	for _, tc := range cases {
		if got := cardModeFor(tc.boxType); got != tc.want {
			t.Errorf("cardModeFor(%q) = %v, want %v", tc.boxType, got, tc.want)
		}
	}
}
