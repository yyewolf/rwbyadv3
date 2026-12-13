package config

import (
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// settingToggle is one guild-wide feature an administrator can turn on or off.
type settingToggle struct {
	key   string
	label string
	get   func(*models.GuildSetting) bool
	set   func(*models.GuildSetting, bool)
}

// toggles are the settings /config toggle can flip, keyed as their command
// choice values.
var toggles = []settingToggle{
	{
		key:   SettingDuels,
		label: "Duels",
		get:   func(s *models.GuildSetting) bool { return s.DuelsEnabled },
		set:   func(s *models.GuildSetting, on bool) { s.DuelsEnabled = on },
	},
	{
		key:   SettingMarketAnnouncement,
		label: "Market announcements",
		get:   func(s *models.GuildSetting) bool { return s.MarketAnnouncements },
		set:   func(s *models.GuildSetting, on bool) { s.MarketAnnouncements = on },
	},
	{
		key:   SettingArenas,
		label: "Arenas",
		get:   func(s *models.GuildSetting) bool { return s.ArenasEnabled },
		set:   func(s *models.GuildSetting, on bool) { s.ArenasEnabled = on },
	},
}

// toggleByKey resolves a /config toggle setting value.
func toggleByKey(key string) (settingToggle, bool) {
	for _, t := range toggles {
		if t.key == key {
			return t, true
		}
	}

	return settingToggle{}, false
}
