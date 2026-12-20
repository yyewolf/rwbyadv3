package cards

// IsLootable reports whether the card may come out of a loot box pick.
// Unset counts as lootable; a card or variant opts out with
// lootable: false. Unlootable cards stay in the loaded set, so owned
// copies keep rendering everywhere.
func (c *Card) IsLootable() bool {
	return c.Lootable == nil || *c.Lootable
}
