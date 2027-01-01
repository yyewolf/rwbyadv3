package cards

import (
	"testing"
	"time"
)

func TestSetReleases(t *testing.T) {
	t.Cleanup(func() { SetReleases(nil) })
	held, own := false, false
	base := &Card{ID: "coco", Lootable: &held}
	summer := &Card{ID: "coco/summer", Lootable: base.Lootable, Parent: base}
	easter := &Card{ID: "coco/easter", Lootable: &own, Parent: base}
	other := &Card{ID: "fox", Lootable: &held}

	if base.IsLootable() {
		t.Fatal("a held back card is lootable before its release")
	}
	SetReleases(map[string]time.Time{"coco": time.Date(2027, 1, 8, 18, 30, 0, 0, time.UTC)})
	if !base.IsLootable() || !summer.IsLootable() {
		t.Error("the released card and its variant are not lootable")
	}
	if easter.IsLootable() {
		t.Error("a variant held back by its own entry was released")
	}
	if other.IsLootable() {
		t.Error("another card was released")
	}
	if at, ok := base.ReleasedAt(); !ok || !at.Equal(time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("ReleasedAt = %v, %v", at, ok)
	}
}
