package settings

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestGuildToggle(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		found  bool
		getter func(*models.GuildSetting) bool
	}{
		{name: "duels", key: "duels", found: true, getter: func(s *models.GuildSetting) bool { return s.DuelsEnabled }},
		{name: "market announcements", key: "market_announcements", found: true, getter: func(s *models.GuildSetting) bool { return s.MarketAnnouncements }},
		{name: "box drops", key: "box_drops", found: true, getter: func(s *models.GuildSetting) bool { return s.BoxDropsEnabled }},
		{name: "hunts", key: "hunts", found: true, getter: func(s *models.GuildSetting) bool { return s.HuntAnnouncements }},
		{name: "arenas", key: "arenas", found: true, getter: func(s *models.GuildSetting) bool { return s.ArenasEnabled }},
		{name: "unknown", key: "boxes", found: false},
		{name: "case sensitive", key: "Duels", found: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toggle, ok := GuildToggle(tc.key)
			if ok != tc.found {
				t.Fatalf("GuildToggle(%q) found = %v, want %v", tc.key, ok, tc.found)
			}
			if !ok {
				return
			}

			s := models.DefaultGuildSetting("guild")

			toggle.Set(s, false)
			if toggle.Get(s) {
				t.Errorf("%s: Set(false) then Get() = true, want false", tc.key)
			}

			toggle.Set(s, true)
			if !toggle.Get(s) {
				t.Errorf("%s: Set(true) then Get() = false, want true", tc.key)
			}

			if !tc.getter(s) {
				t.Errorf("%s: toggle writes a different field than expected", tc.key)
			}
		})
	}
}

func TestPlayerToggle(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		found  bool
		getter func(*models.PlayerSetting) bool
	}{
		{name: "level up", key: "level_up", found: true, getter: func(s *models.PlayerSetting) bool { return s.NotifyLevelUp }},
		{name: "card level up", key: "card_level_up", found: true, getter: func(s *models.PlayerSetting) bool { return s.NotifyCardLevelUp }},
		{name: "market", key: "market", found: true, getter: func(s *models.PlayerSetting) bool { return s.NotifyMarket }},
		{name: "trades", key: "trades", found: true, getter: func(s *models.PlayerSetting) bool { return s.NotifyTrades }},
		{name: "missions", key: "missions", found: true, getter: func(s *models.PlayerSetting) bool { return s.NotifyMissions }},
		{name: "unknown", key: "arenas", found: false},
		{name: "case sensitive", key: "Market", found: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toggle, ok := PlayerToggle(tc.key)
			if ok != tc.found {
				t.Fatalf("PlayerToggle(%q) found = %v, want %v", tc.key, ok, tc.found)
			}
			if !ok {
				return
			}

			s := models.DefaultPlayerSettings("player")

			toggle.Set(s, false)
			if toggle.Get(s) {
				t.Errorf("%s: Set(false) then Get() = true, want false", tc.key)
			}

			toggle.Set(s, true)
			if !toggle.Get(s) {
				t.Errorf("%s: Set(true) then Get() = false, want true", tc.key)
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
	if !s.BoxDropsEnabled {
		t.Error("BoxDropsEnabled = false, want true")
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
