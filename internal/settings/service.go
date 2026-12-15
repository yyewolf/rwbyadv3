package settings

import (
	"context"
	"errors"
	"log/slog"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Errors the settings API turns into its own codes.
var (
	// ErrUnknownSetting is returned when a key is not one of the toggles.
	ErrUnknownSetting = errors.New("settings: unknown setting key")
	// ErrNotManager is returned when the user may not change a server's
	// settings.
	ErrNotManager = errors.New("settings: the user cannot manage this server")
	// ErrUnknownChannel is returned when a channel is not one of the
	// server's text channels.
	ErrUnknownChannel = errors.New("settings: unknown channel")
)

// ToggleState is one switch as the screen shows it.
type ToggleState struct {
	Key     string
	Label   string
	Enabled bool
}

// PlayerSettings is a player's DM toggles.
type PlayerSettings struct {
	Toggles []ToggleState
}

// GuildSettings is a server's settings as the requesting member may see
// them. A non-manager gets the channel only: the channel and toggle lists
// stay empty.
type GuildSettings struct {
	CanManage bool
	ChannelID string
	Channels  []Channel
	Toggles   []ToggleState
}

// Service serves the settings the Activity screen shows: the player's DM
// toggles, and the server's toggles and announcement channel for its
// managers. Who may change a server is re-asked on every call: the screen
// never decides that.
type Service struct {
	db      *models.DB
	discord Discord
}

// NewService builds the settings service. discord is the bot's REST client
// in production; tests pass a fake.
func NewService(db *models.DB, discord Discord) *Service {
	return &Service{db: db, discord: discord}
}

// ForPlayer is the player's DM toggles, as the screen shows them.
func (s *Service) ForPlayer(ctx context.Context, playerID string) (*PlayerSettings, error) {
	setting, err := playerSettingFor(ctx, s.db, playerID)
	if err != nil {
		return nil, err
	}
	return &PlayerSettings{Toggles: playerToggles(setting)}, nil
}

// SetPlayer flips one DM toggle and answers the updated block.
func (s *Service) SetPlayer(ctx context.Context, playerID, key string, enabled bool) (*PlayerSettings, error) {
	toggle, ok := PlayerToggle(key)
	if !ok {
		return nil, ErrUnknownSetting
	}

	setting, err := playerSettingFor(ctx, s.db, playerID)
	if err != nil {
		return nil, err
	}
	toggle.Set(setting, enabled)
	if _, err := s.db.PlayerSettings.Upsert(ctx, setting, ant.OnConflict(&models.PlayerSettings.PlayerID)); err != nil {
		return nil, err
	}

	return &PlayerSettings{Toggles: playerToggles(setting)}, nil
}

// ForGuild is a server's settings as the member may see them. A DM (no
// guild) has nothing to configure.
func (s *Service) ForGuild(ctx context.Context, guildID, userID string) (*GuildSettings, error) {
	if guildID == "" {
		return &GuildSettings{}, nil
	}

	setting, err := s.db.GuildSettingFor(ctx, guildID)
	if err != nil {
		return nil, err
	}
	can, err := s.discord.CanManage(ctx, guildID, userID)
	if err != nil {
		return nil, err
	}
	return s.guildBlock(ctx, setting, can)
}

// SetGuildToggle flips one server toggle for a manager and answers the
// updated block.
func (s *Service) SetGuildToggle(ctx context.Context, guildID, userID, key string, enabled bool) (*GuildSettings, error) {
	if err := s.checkManager(ctx, guildID, userID); err != nil {
		return nil, err
	}
	toggle, ok := GuildToggle(key)
	if !ok {
		return nil, ErrUnknownSetting
	}

	setting, err := s.db.GuildSettingFor(ctx, guildID)
	if err != nil {
		return nil, err
	}
	toggle.Set(setting, enabled)
	if err := s.db.SaveGuildSetting(ctx, setting); err != nil {
		return nil, err
	}

	// The same line /config logs, so both ways in leave the same trail.
	slog.Info("guild setting changed",
		"guild_id", guildID,
		"setting", toggle.Key,
		"enabled", enabled,
		"admin_id", userID,
	)

	return s.guildBlock(ctx, setting, true)
}

// SetGuildChannel points the server's announcements at one of its text
// channels; an empty id clears the channel again.
func (s *Service) SetGuildChannel(ctx context.Context, guildID, userID, channelID string) (*GuildSettings, error) {
	if err := s.checkManager(ctx, guildID, userID); err != nil {
		return nil, err
	}
	if channelID != "" {
		channels, err := s.discord.TextChannels(ctx, guildID)
		if err != nil {
			return nil, err
		}
		found := false
		for _, ch := range channels {
			if ch.ID == channelID {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrUnknownChannel
		}
	}

	setting, err := s.db.GuildSettingFor(ctx, guildID)
	if err != nil {
		return nil, err
	}
	if channelID == "" {
		setting.NotificationChannelID = nil
	} else {
		id := channelID
		setting.NotificationChannelID = &id
	}
	if err := s.db.SaveGuildSetting(ctx, setting); err != nil {
		return nil, err
	}

	slog.Info("guild setting changed",
		"guild_id", guildID,
		"setting", "channel",
		"channel_id", channelID,
		"admin_id", userID,
	)

	return s.guildBlock(ctx, setting, true)
}

// checkManager re-asks Discord whether the user may change this server.
func (s *Service) checkManager(ctx context.Context, guildID, userID string) error {
	can, err := s.discord.CanManage(ctx, guildID, userID)
	if err != nil {
		return err
	}
	if !can {
		return ErrNotManager
	}
	return nil
}

// guildBlock is the server part of an answer. A manager gets the toggle
// states and the channels the announcement channel could point at; anyone
// else gets the channel only.
func (s *Service) guildBlock(ctx context.Context, setting *models.GuildSetting, canManage bool) (*GuildSettings, error) {
	out := &GuildSettings{CanManage: canManage, ChannelID: channelOf(setting)}
	if !canManage {
		return out, nil
	}

	channels, err := s.discord.TextChannels(ctx, setting.GuildID)
	if err != nil {
		return nil, err
	}
	out.Channels = channels
	out.Toggles = guildToggles(setting)
	return out, nil
}

// playerSettingFor loads a player's settings, or the defaults when they
// have no row yet.
func playerSettingFor(ctx context.Context, db *models.DB, playerID string) (*models.PlayerSetting, error) {
	setting, err := db.PlayerSettings.
		Where(ant.Eq(&models.PlayerSettings.PlayerID, playerID)).
		First(ctx)
	if err != nil {
		if !models.IsNotFound(err) {
			return nil, err
		}
		return models.DefaultPlayerSettings(playerID), nil
	}
	return setting, nil
}

// playerToggles reads every player switch out of a setting row.
func playerToggles(setting *models.PlayerSetting) []ToggleState {
	out := make([]ToggleState, 0, len(PlayerToggles))
	for _, t := range PlayerToggles {
		out = append(out, ToggleState{Key: t.Key, Label: t.Label, Enabled: t.Get(setting)})
	}
	return out
}

// guildToggles reads every server switch out of a setting row.
func guildToggles(setting *models.GuildSetting) []ToggleState {
	out := make([]ToggleState, 0, len(GuildToggles))
	for _, t := range GuildToggles {
		out = append(out, ToggleState{Key: t.Key, Label: t.Label, Enabled: t.Get(setting)})
	}
	return out
}

// channelOf is a setting row's announcement channel, or "" for none.
func channelOf(setting *models.GuildSetting) string {
	if setting.NotificationChannelID == nil {
		return ""
	}
	return *setting.NotificationChannelID
}
