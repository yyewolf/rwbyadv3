package shop

import (
	"errors"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestPrice(t *testing.T) {
	tests := []struct {
		name          string
		item          Item
		amount        int64
		backpackLevel int64
		want          int64
		wantErr       error
	}{
		{name: "xp boost one hour", item: ItemXPBoost, amount: 1, want: 325},
		{name: "xp boost three hours", item: ItemXPBoost, amount: 3, want: 975},
		{name: "boxes one pack", item: ItemBoxes, amount: 1, want: 1750},
		{name: "boxes two packs", item: ItemBoxes, amount: 2, want: 3500},
		{name: "rare boxes one pack", item: ItemRareBoxes, amount: 1, want: 5000},
		{name: "rare boxes four packs", item: ItemRareBoxes, amount: 4, want: 20000},
		{name: "box exchange is free", item: ItemBoxExchange, amount: 2, want: 0},
		{name: "backpack first slot", item: ItemBackpack, amount: 1, backpackLevel: 1, want: 17000},
		{name: "backpack ignores amount", item: ItemBackpack, amount: 7, backpackLevel: 3, want: 41000},
		{name: "special box", item: ItemSpecialBox, amount: 1, want: 5},
		{name: "three special boxes", item: ItemSpecialBox, amount: 3, want: 15},
		{name: "grimm boxes one pack", item: ItemGrimmBoxes, amount: 1, want: 1750},
		{name: "grimm boxes two packs", item: ItemGrimmBoxes, amount: 2, want: 3500},
		{name: "rare grimm box", item: ItemRareGrimmBox, amount: 1, want: 5},
		{name: "three rare grimm boxes", item: ItemRareGrimmBox, amount: 3, want: 15},
		{name: "unknown item", item: Item("grimm_box"), amount: 1, wantErr: errUnknownItem},
		{name: "zero amount", item: ItemBoxes, amount: 0, wantErr: ErrBadAmount},
		{name: "negative amount", item: ItemRareBoxes, amount: -2, wantErr: ErrBadAmount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Price(tt.item, tt.amount, tt.backpackLevel)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Price(%q, %d, %d) err = %v, want %v", tt.item, tt.amount, tt.backpackLevel, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Price(%q, %d, %d) = %d, want %d", tt.item, tt.amount, tt.backpackLevel, got, tt.want)
			}
		})
	}
}

func TestCurrencyOf(t *testing.T) {
	tests := []struct {
		item Item
		want Currency
	}{
		{ItemXPBoost, CurrencyLiens},
		{ItemBoxes, CurrencyLiens},
		{ItemRareBoxes, CurrencyLiens},
		{ItemGrimmBoxes, CurrencyLiens},
		{ItemBackpack, CurrencyLiens},
		{ItemSpecialBox, CurrencyGoldStars},
		{ItemRareGrimmBox, CurrencyGoldStars},
		{ItemBoxExchange, CurrencyNone},
	}

	for _, tt := range tests {
		if got := CurrencyOf(tt.item); got != tt.want {
			t.Errorf("CurrencyOf(%q) = %d, want %d", tt.item, got, tt.want)
		}
	}
}

func TestBoxTypeOf(t *testing.T) {
	tests := []struct {
		item    Item
		want    models.LootBoxType
		wantErr error
	}{
		{ItemBoxes, models.LootBoxClassic, nil},
		{ItemGrimmBoxes, models.LootBoxClassicGrimm, nil},
		{ItemRareBoxes, models.LootBoxRare, nil},
		{ItemRareGrimmBox, models.LootBoxRareGrimm, nil},
		{ItemSpecialBox, models.LootBoxSpecial, nil},
		{ItemXPBoost, "", errUnknownItem},
	}

	for _, tt := range tests {
		got, err := BoxTypeOf(tt.item)
		if !errors.Is(err, tt.wantErr) {
			t.Errorf("BoxTypeOf(%q) err = %v, want %v", tt.item, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("BoxTypeOf(%q) = %q, want %q", tt.item, got, tt.want)
		}
	}
}

func TestBoxesGained(t *testing.T) {
	tests := []struct {
		item Item
		want int64
	}{
		{ItemBoxes, 2},
		{ItemRareBoxes, 3},
		{ItemSpecialBox, 1},
		{ItemGrimmBoxes, 2},
		{ItemRareGrimmBox, 1},
		{ItemXPBoost, 0},
		{ItemBoxExchange, 0},
		{ItemBackpack, 0},
	}

	for _, tt := range tests {
		if got := BoxesGained(tt.item); got != tt.want {
			t.Errorf("BoxesGained(%q) = %d, want %d", tt.item, got, tt.want)
		}
	}
}

func TestBoxesFit(t *testing.T) {
	tests := []struct {
		name          string
		currentBoxes  int64
		gained        int64
		backpackLevel int64
		want          bool
	}{
		{name: "empty backpack", currentBoxes: 0, gained: 2, backpackLevel: 2, want: true},
		{name: "exactly fills", currentBoxes: 0, gained: 3, backpackLevel: 3, want: true},
		{name: "one too many", currentBoxes: 1, gained: 3, backpackLevel: 3, want: false},
		{name: "full backpack", currentBoxes: 5, gained: 1, backpackLevel: 5, want: false},
		{name: "growing keeps the limit", currentBoxes: 5, gained: 0, backpackLevel: 5, want: true},
		{name: "exchange shrinks", currentBoxes: 10, gained: -9, backpackLevel: 10, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BoxesFit(tt.currentBoxes, tt.gained, tt.backpackLevel); got != tt.want {
				t.Errorf("BoxesFit(%d, %d, %d) = %v, want %v", tt.currentBoxes, tt.gained, tt.backpackLevel, got, tt.want)
			}
		})
	}
}

func TestExchangeNeed(t *testing.T) {
	tests := []struct {
		amount int64
		want   int64
	}{
		{amount: 1, want: 10},
		{amount: 3, want: 30},
	}

	for _, tt := range tests {
		if got := ExchangeNeed(tt.amount); got != tt.want {
			t.Errorf("ExchangeNeed(%d) = %d, want %d", tt.amount, got, tt.want)
		}
	}
}

func TestBoostEnd(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	hour := time.Hour

	tests := []struct {
		name       string
		currentEnd time.Time
		active     bool
		hours      int64
		want       time.Time
	}{
		{
			name:  "no boost starts now",
			hours: 1,
			want:  now.Add(hour),
		},
		{
			name:       "active boost extends its end",
			hours:      1,
			currentEnd: now.Add(2 * hour),
			active:     true,
			want:       now.Add(3 * hour),
		},
		{
			name:       "two hours on an active boost",
			hours:      2,
			currentEnd: now.Add(2 * hour),
			active:     true,
			want:       now.Add(4 * hour),
		},
		{
			name:       "expired boost starts now",
			hours:      1,
			currentEnd: now.Add(-hour),
			active:     false,
			want:       now.Add(hour),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BoostEnd(tt.currentEnd, tt.active, now, tt.hours); !got.Equal(tt.want) {
				t.Errorf("BoostEnd(%v, %v, %v, %d) = %v, want %v", tt.currentEnd, tt.active, now, tt.hours, got, tt.want)
			}
		})
	}
}
