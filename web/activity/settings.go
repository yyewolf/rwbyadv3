package activity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/settings"
	"github.com/yyewolf/rwbyadv3/internal/values"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerSettings adds the settings endpoints to g. NewHandler passes the
// session guard the /me endpoint uses; tests pass their own.
func (h *Handler) registerSettings(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Get(g, "/settings", h.getSettings, requireAuth)
	huma.Put(g, "/settings/player", h.putPlayerSettings, requireAuth)
	huma.Put(g, "/settings/guild", h.putGuildSettings, requireAuth)
}

// The settings screen's wire shapes: plain JSON, like the Activity's other
// endpoints.
type activityToggle struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}

type activityChannel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type activityPlayerSettings struct {
	Toggles []activityToggle `json:"toggles"`
}

// activityGuildSettings is the server part of the answer; null when the
// Activity runs in a DM. A non-manager sees empty channels and toggles.
type activityGuildSettings struct {
	CanManage bool              `json:"canManage"`
	ChannelID string            `json:"channelId"`
	Channels  []activityChannel `json:"channels"`
	Toggles   []activityToggle  `json:"toggles"`
}

type activitySettings struct {
	Player activityPlayerSettings `json:"player"`
	Guild  *activityGuildSettings `json:"guild"`
}

type settingsInstanceInput struct {
	Instance string `query:"instance" maxLength:"64"`
}

type settingsOutput struct {
	Body activitySettings
}

// getSettings answers what the screen shows: the player's DM toggles, and
// the server's settings when the Activity runs in one.
func (h *Handler) getSettings(ctx context.Context, in *settingsInstanceInput) (*settingsOutput, error) {
	session := websession.GetSessionFromContext(ctx)

	guildID, err := h.guildOf(ctx, in.Instance, session.PlayerID)
	if err != nil {
		return nil, err
	}

	player, err := h.settings.ForPlayer(ctx, session.PlayerID)
	if err != nil {
		slog.Error("activity settings: could not load the player's settings", "err", err)
		return nil, api.InternalError("could not load the settings")
	}
	out := &settingsOutput{Body: activitySettings{Player: playerBlock(player)}}

	if guildID == "" {
		return out, nil // a DM: no server to configure
	}
	guild, err := h.settings.ForGuild(ctx, guildID, session.PlayerID)
	if err != nil {
		slog.Error("activity settings: could not load the guild's settings", "err", err, "guild_id", guildID)
		return nil, api.InternalError("could not load the settings")
	}
	out.Body.Guild = guildBlock(guild)
	return out, nil
}

type playerSettingsInput struct {
	Body struct {
		Key     string `json:"key" maxLength:"64"`
		Enabled bool   `json:"enabled"`
	}
}

type playerSettingsOutput struct {
	Body activityPlayerSettings
}

// putPlayerSettings flips one DM toggle and answers the updated block.
func (h *Handler) putPlayerSettings(ctx context.Context, in *playerSettingsInput) (*playerSettingsOutput, error) {
	session := websession.GetSessionFromContext(ctx)

	player, err := h.settings.SetPlayer(ctx, session.PlayerID, in.Body.Key, in.Body.Enabled)
	if err != nil {
		return nil, settingsAPIError(err)
	}
	return &playerSettingsOutput{Body: playerBlock(player)}, nil
}

type guildSettingsInput struct {
	Instance string `query:"instance" maxLength:"64"`
	Body     struct {
		Key       *string `json:"key,omitempty" maxLength:"64"`
		Enabled   *bool   `json:"enabled,omitempty"`
		ChannelID *string `json:"channelId,omitempty" maxLength:"64"`
	}
}

type guildSettingsOutput struct {
	Body activityGuildSettings
}

// putGuildSettings changes one server setting — a toggle or the
// announcement channel — and answers the updated block. The guild comes
// only from the instance and the Manage Server check runs again here.
func (h *Handler) putGuildSettings(ctx context.Context, in *guildSettingsInput) (*guildSettingsOutput, error) {
	session := websession.GetSessionFromContext(ctx)

	guildID, err := h.guildOf(ctx, in.Instance, session.PlayerID)
	if err != nil {
		return nil, err
	}
	if guildID == "" {
		return nil, badRequest("this Activity is not in a server")
	}

	var (
		guild *settings.GuildSettings
		body  = in.Body
	)
	switch {
	case body.ChannelID != nil:
		if body.Key != nil || body.Enabled != nil {
			return nil, badRequest("set either a channel or a toggle, not both")
		}
		guild, err = h.settings.SetGuildChannel(ctx, guildID, session.PlayerID, *body.ChannelID)
	case body.Key != nil:
		if body.Enabled == nil {
			return nil, badRequest("enabled is required with key")
		}
		guild, err = h.settings.SetGuildToggle(ctx, guildID, session.PlayerID, *body.Key, *body.Enabled)
	default:
		return nil, badRequest("nothing to change")
	}
	if err != nil {
		return nil, settingsAPIError(err)
	}
	return &guildSettingsOutput{Body: *guildBlock(guild)}, nil
}

// guildOf resolves the Activity instance's guild ("" for a DM) with the
// same lookup the arena hub uses, and turns its refusals into API errors.
func (h *Handler) guildOf(ctx context.Context, instance, playerID string) (string, error) {
	if instance == "" {
		return "", badRequest("the instance query parameter is required")
	}

	guildID, err := activities.GuildOf(ctx, h.instances, instance, playerID, h.deps.Config.Mode == values.Dev)
	if err != nil {
		if errors.Is(err, activities.ErrForeignInstance) || errors.Is(err, activities.ErrNoInstance) {
			return "", api.NewStatusError(http.StatusForbidden,
				api.ErrorCode("foreign_instance"), "this Activity was not launched by you")
		}
		slog.Error("activity settings: could not read the activity instance", "err", err, "instance", instance)
		return "", api.InternalError("could not read the activity instance")
	}
	return guildID, nil
}

// badRequest is a plain 400 refusal, the code the Activity's own
// endpoints answer with.
func badRequest(message string) error {
	return api.NewStatusError(http.StatusBadRequest, api.ErrorCode("bad_request"), message)
}

// settingsAPIError turns a settings service error into the API error the
// page reads its codes from; anything else is an internal error.
func settingsAPIError(err error) error {
	switch {
	case errors.Is(err, settings.ErrUnknownSetting):
		return api.NewStatusError(http.StatusBadRequest,
			api.ErrorCode("unknown_setting"), "unknown setting")
	case errors.Is(err, settings.ErrUnknownChannel):
		return api.NewStatusError(http.StatusBadRequest,
			api.ErrorCode("unknown_channel"), "that channel is not in this server")
	case errors.Is(err, settings.ErrNotManager):
		return api.NewStatusError(http.StatusForbidden,
			api.ErrorCode("not_manager"), "only members with Manage Server can change this server's settings")
	}
	slog.Error("activity settings: unexpected error", "err", err)
	return api.InternalError("could not save the settings")
}

// playerBlock maps the service's player settings to the wire shape, keeping
// empty lists [] rather than null.
func playerBlock(ps *settings.PlayerSettings) activityPlayerSettings {
	out := activityPlayerSettings{Toggles: make([]activityToggle, 0, len(ps.Toggles))}
	for _, t := range ps.Toggles {
		out.Toggles = append(out.Toggles, activityToggle{Key: t.Key, Label: t.Label, Enabled: t.Enabled})
	}
	return out
}

// guildBlock maps the service's guild settings to the wire shape.
func guildBlock(gs *settings.GuildSettings) *activityGuildSettings {
	out := &activityGuildSettings{
		CanManage: gs.CanManage,
		ChannelID: gs.ChannelID,
		Channels:  make([]activityChannel, 0, len(gs.Channels)),
		Toggles:   make([]activityToggle, 0, len(gs.Toggles)),
	}
	for _, c := range gs.Channels {
		out.Channels = append(out.Channels, activityChannel{ID: c.ID, Name: c.Name})
	}
	for _, t := range gs.Toggles {
		out.Toggles = append(out.Toggles, activityToggle{Key: t.Key, Label: t.Label, Enabled: t.Enabled})
	}
	return out
}
