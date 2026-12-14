package stats

// HasChance rolls true with probability percent/100. The percent is in
// 0..100, so 12.5 means a 12.5% chance.
func HasChance(percent float64) bool {
	return r.Float64()*100 < percent
}
