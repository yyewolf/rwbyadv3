package admin

import "github.com/yyewolf/rwbyadv3/internal/models"

// cardMode says how a box type uses the /admin give-box card option.
type cardMode int

const (
	// cardNone: the box opens any card, a given card is a mistake.
	cardNone cardMode = iota
	// cardRequired: the box yields exactly this card.
	cardRequired
	// cardOptional: the box yields this card, or any card when empty.
	cardOptional
)

// cardModeFor maps a box type to how it uses the card option.
func cardModeFor(t models.LootBoxType) cardMode {
	switch t {
	case models.LootBoxSpecial:
		return cardRequired
	case models.LootBoxLimited:
		return cardOptional
	default:
		return cardNone
	}
}

// boxTypeValid reports whether a /admin give-box type is one the bot grants.
func boxTypeValid(t models.LootBoxType) bool {
	switch t {
	case models.LootBoxClassic, models.LootBoxRare, models.LootBoxSpecial, models.LootBoxLimited:
		return true
	}
	return false
}
