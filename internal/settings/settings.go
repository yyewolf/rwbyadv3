// Package settings holds the player and guild toggles shared by the /settings
// and /config commands and the Activity settings screen. Keys are stored in
// component ids and sent over the wire, so they must never change.
package settings

import (
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Setting keys as they appear in the /config toggle command.
const (
	SettingDuels              = "duels"
	SettingMarketAnnouncement = "market_announcements"
	SettingArenas             = "arenas"
	SettingBoxDrops           = "box_drops"
	SettingHunts              = "hunts"
)

// Toggle is one switch a player or server administrator can turn on or off.
type Toggle[T any] struct {
	Key   string
	Label string
	Get   func(*T) bool
	Set   func(*T, bool)
}

// PlayerToggles are the direct-message settings a player can flip, in display
// order.
var PlayerToggles = []Toggle[models.PlayerSetting]{
	{
		Key:   "level_up",
		Label: "Level up DMs",
		Get:   func(s *models.PlayerSetting) bool { return s.NotifyLevelUp },
		Set:   func(s *models.PlayerSetting, on bool) { s.NotifyLevelUp = on },
	},
	{
		Key:   "card_level_up",
		Label: "Card level up DMs",
		Get:   func(s *models.PlayerSetting) bool { return s.NotifyCardLevelUp },
		Set:   func(s *models.PlayerSetting, on bool) { s.NotifyCardLevelUp = on },
	},
	{
		Key:   "market",
		Label: "Market DMs",
		Get:   func(s *models.PlayerSetting) bool { return s.NotifyMarket },
		Set:   func(s *models.PlayerSetting, on bool) { s.NotifyMarket = on },
	},
	{
		Key:   "trades",
		Label: "Trade DMs",
		Get:   func(s *models.PlayerSetting) bool { return s.NotifyTrades },
		Set:   func(s *models.PlayerSetting, on bool) { s.NotifyTrades = on },
	},
	{
		Key:   "missions",
		Label: "Mission DMs",
		Get:   func(s *models.PlayerSetting) bool { return s.NotifyMissions },
		Set:   func(s *models.PlayerSetting, on bool) { s.NotifyMissions = on },
	},
}

// GuildToggles are the settings /config toggle can flip, in display order.
var GuildToggles = []Toggle[models.GuildSetting]{
	{
		Key:   SettingDuels,
		Label: "Duels",
		Get:   func(s *models.GuildSetting) bool { return s.DuelsEnabled },
		Set:   func(s *models.GuildSetting, on bool) { s.DuelsEnabled = on },
	},
	{
		Key:   SettingMarketAnnouncement,
		Label: "Market announcements",
		Get:   func(s *models.GuildSetting) bool { return s.MarketAnnouncements },
		Set:   func(s *models.GuildSetting, on bool) { s.MarketAnnouncements = on },
	},
	{
		Key:   SettingArenas,
		Label: "Arenas",
		Get:   func(s *models.GuildSetting) bool { return s.ArenasEnabled },
		Set:   func(s *models.GuildSetting, on bool) { s.ArenasEnabled = on },
	},
	{
		Key:   SettingBoxDrops,
		Label: "Box drops",
		Get:   func(s *models.GuildSetting) bool { return s.BoxDropsEnabled },
		Set:   func(s *models.GuildSetting, on bool) { s.BoxDropsEnabled = on },
	},
	{
		Key:   SettingHunts,
		Label: "Community hunts",
		Get:   func(s *models.GuildSetting) bool { return s.HuntAnnouncements },
		Set:   func(s *models.GuildSetting, on bool) { s.HuntAnnouncements = on },
	},
}

// PlayerToggle resolves a player setting key.
func PlayerToggle(key string) (Toggle[models.PlayerSetting], bool) {
	return toggleByKey(PlayerToggles, key)
}

// GuildToggle resolves a guild setting key.
func GuildToggle(key string) (Toggle[models.GuildSetting], bool) {
	return toggleByKey(GuildToggles, key)
}

func toggleByKey[T any](toggles []Toggle[T], key string) (Toggle[T], bool) {
	for _, t := range toggles {
		if t.Key == key {
			return t, true
		}
	}

	return Toggle[T]{}, false
}
