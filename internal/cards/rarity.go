package cards

// RarityNames are the rarities, common to collector, indexed by their number.
var RarityNames = [...]string{"Common", "Uncommon", "Rare", "Very Rare", "Legendary", "Collector"}

// RarityName is a rarity's name, "" for a number that is none.
func RarityName(rarity int) string {
	if rarity < 0 || rarity >= len(RarityNames) {
		return ""
	}
	return RarityNames[rarity]
}
