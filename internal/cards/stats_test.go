package cards

import (
	"math"
	"testing"
)

func TestComputeStatsMatchesLegacy(t *testing.T) {
	def := &Card{
		ID: "test-card",
		BaseStats: BaseStats{
			Health:  175,
			Armor:   15,
			Damage:  52,
			Healing: 0,
			Speed:   5,
		},
	}

	const (
		level  = int64(10)
		iv     = 50.0
		rarity = 2
		buffs  = 1
	)

	got := ComputeStats(def, level, iv, rarity, buffs)

	// Legacy formula copied from the old models.Card.GenerateStats.
	wantHealth := int(float64(def.BaseStats.Health) + float64(18*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/4.6)*math.Pow(3, float64(buffs)/7.0))
	wantArmor := int(float64(def.BaseStats.Armor) + float64(8*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/11.8)*math.Pow(3, float64(buffs)/14.0))
	wantDamage := int(float64(def.BaseStats.Damage) + float64(9*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/4.6)*math.Pow(3, float64(buffs)/7.0))
	wantHealing := int(float64(def.BaseStats.Healing) + float64(11*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/9.0)*math.Pow(3, float64(buffs)/10.0))
	wantSpeed := int(def.BaseStats.Speed)

	if got.Health != wantHealth {
		t.Errorf("Health = %d, want %d", got.Health, wantHealth)
	}
	if got.Armor != wantArmor {
		t.Errorf("Armor = %d, want %d", got.Armor, wantArmor)
	}
	if got.Damage != wantDamage {
		t.Errorf("Damage = %d, want %d", got.Damage, wantDamage)
	}
	if got.Healing != wantHealing {
		t.Errorf("Healing = %d, want %d", got.Healing, wantHealing)
	}
	if got.Speed != wantSpeed {
		t.Errorf("Speed = %d, want %d", got.Speed, wantSpeed)
	}
}

func TestComputeStatsAura(t *testing.T) {
	def := &Card{
		ID: "test-card",
		BaseStats: BaseStats{
			Aura: 40,
		},
	}

	const (
		iv     = 75.0
		rarity = 3
		buffs  = 2
	)

	if got := ComputeStats(def, 0, iv, rarity, buffs).Aura; got != def.BaseStats.Aura {
		t.Errorf("Aura at level 0 = %d, want base %d", got, def.BaseStats.Aura)
	}

	const level = int64(5)
	want := int(float64(def.BaseStats.Aura) + float64(10*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/6.0)*math.Pow(3, float64(buffs)/9.0))
	if got := ComputeStats(def, level, iv, rarity, buffs).Aura; got != want {
		t.Errorf("Aura at level %d = %d, want %d", level, got, want)
	}
}
