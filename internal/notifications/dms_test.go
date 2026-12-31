package notifications

import (
	"errors"
	"fmt"
	"testing"

	"github.com/disgoorg/disgo/rest"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestDmAllowed(t *testing.T) {
	off := func(v bool) *models.PlayerSetting {
		s := models.DefaultPlayerSettings("1")
		s.NotifyLevelUp = v
		s.NotifyCardLevelUp = v
		s.NotifyMarket = v
		s.NotifyTrades = v
		s.NotifyMissions = v
		return s
	}

	tests := []struct {
		name     string
		category string
		settings *models.PlayerSetting
		want     bool
	}{
		{name: "no row means allowed", category: DmCategoryMarket, settings: nil, want: true},
		{name: "defaults allow everything", category: DmCategoryMarket, settings: models.DefaultPlayerSettings("1"), want: true},
		{name: "level up allowed", category: DmCategoryLevelUp, settings: off(true), want: true},
		{name: "card level up blocked", category: DmCategoryCardLevelUp, settings: off(false), want: false},
		{name: "market blocked", category: DmCategoryMarket, settings: off(false), want: false},
		{name: "trades blocked", category: DmCategoryTrades, settings: off(false), want: false},
		{name: "missions blocked", category: DmCategoryMissions, settings: off(false), want: false},
		{name: "dungeons have no setting", category: DmCategoryDungeons, settings: off(false), want: true},
		{name: "daily has no setting", category: DmCategoryDaily, settings: off(false), want: true},
		{name: "unknown category is sent", category: "something_else", settings: off(false), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dmAllowed(tt.category, tt.settings); got != tt.want {
				t.Errorf("dmAllowed(%q, ...) = %v, want %v", tt.category, got, tt.want)
			}
		})
	}
}

func TestDmRefused(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil error", err: nil, want: false},
		{name: "dm closed", err: &rest.Error{Code: rest.JSONErrorCodeCannotSendMessagesToThisUser}, want: true},
		{name: "no mutual guilds", err: &rest.Error{Code: rest.JSONErrorCodeCannotSendMessagesToThisUserDueToHavingNoMutualGuilds}, want: true},
		{name: "unknown channel", err: &rest.Error{Code: rest.JSONErrorCodeUnknownChannel}, want: false},
		{name: "wrapped dm closed", err: fmt.Errorf("create message: %w", &rest.Error{Code: rest.JSONErrorCodeCannotSendMessagesToThisUser}), want: true},
		{name: "plain error", err: errors.New("some transport failure"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dmRefused(tt.err); got != tt.want {
				t.Errorf("dmRefused(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
