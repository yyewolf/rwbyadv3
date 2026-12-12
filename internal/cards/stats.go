package cards

import "math"

// Stats are a fighter's effective stats. Same fields as BaseStats.
type Stats = BaseStats

func ComputeStats(def *Card, level int64, iv float64, rarity, buffs int) Stats {
	return Stats{
		Health:  int(float64(def.BaseStats.Health) + float64(18*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/4.6)*math.Pow(3, float64(buffs)/7.0)),
		Aura:    int(float64(def.BaseStats.Aura) + float64(10*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/6.0)*math.Pow(3, float64(buffs)/9.0)),
		Armor:   int(float64(def.BaseStats.Armor) + float64(8*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/11.8)*math.Pow(3, float64(buffs)/14.0)),
		Damage:  int(float64(def.BaseStats.Damage) + float64(9*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/4.6)*math.Pow(3, float64(buffs)/7.0)),
		Healing: int(float64(def.BaseStats.Healing) + float64(11*level)*float64(iv/100.0)*math.Pow(2, float64(rarity)/9.0)*math.Pow(3, float64(buffs)/10.0)),
		Speed:   def.BaseStats.Speed,
	}
}
