package config

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestToggleByKey(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		found  bool
		getter func(*models.GuildSetting) bool
	}{
		{name: "duels", key: "duels", found: true, getter: func(s *models.GuildSetting) bool { return s.DuelsEnabled }},
		{name: "market announcements", key: "market_announcements", found: true, getter: func(s *models.GuildSetting) bool { return s.MarketAnnouncements }},
		{name: "arenas", key: "arenas", found: true, getter: func(s *models.GuildSetting) bool { return s.ArenasEnabled }},
		{name: "unknown", key: "boxes", found: false},
		{name: "case sensitive", key: "Duels", found: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toggle, ok := toggleByKey(tc.key)
			if ok != tc.found {
				t.Fatalf("toggleByKey(%q) found = %v, want %v", tc.key, ok, tc.found)
			}
			if !ok {
				return
			}

			s := models.DefaultGuildSetting("guild")

			toggle.set(s, false)
			if toggle.get(s) {
				t.Errorf("%s: set(false) then get() = true, want false", tc.key)
			}

			toggle.set(s, true)
			if !toggle.get(s) {
				t.Errorf("%s: set(true) then get() = false, want true", tc.key)
			}

			if !tc.getter(s) {
				t.Errorf("%s: toggle writes a different field than expected", tc.key)
			}
		})
	}
}

func TestDefaultGuildSetting(t *testing.T) {
	s := models.DefaultGuildSetting("guild-1")

	if s.GuildID != "guild-1" {
		t.Errorf("GuildID = %q, want %q", s.GuildID, "guild-1")
	}
	if !s.DuelsEnabled {
		t.Error("DuelsEnabled = false, want true")
	}
	if !s.ArenasEnabled {
		t.Error("ArenasEnabled = false, want true")
	}
	if s.MarketAnnouncements {
		t.Error("MarketAnnouncements = true, want false")
	}
	if s.NotificationChannelID != nil {
		t.Errorf("NotificationChannelID = %v, want nil", s.NotificationChannelID)
	}
}
