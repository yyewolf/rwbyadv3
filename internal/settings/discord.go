package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

// Discord answers the settings screen's questions about a server: who may
// manage it and which channels it has. The bot's REST client is one; tests
// use a fake.
type Discord interface {
	// CanManage reports whether the user manages the server: its owner, or
	// a member whose roles (or @everyone) grant Administrator or Manage
	// Server.
	CanManage(ctx context.Context, guildID, userID string) (bool, error)
	// TextChannels lists the server's text channels, sorted by position.
	TextChannels(ctx context.Context, guildID string) ([]Channel, error)
}

// Channel is one server text channel the announcement channel can point at.
type Channel struct {
	ID   string
	Name string
}

// NewBotDiscord builds the Discord lookups on the bot's REST client.
func NewBotDiscord(restClient rest.Rest) Discord {
	return botDiscord{rest: restClient}
}

// botDiscord asks the bot's REST client.
type botDiscord struct {
	rest rest.Rest
}

// CanManage asks Discord for the guild (its owner and every role's
// permissions) and the member (the roles they wear): the owner always
// manages, and @everyone — the role wearing the guild's own id, never in a
// member's role list — and the worn roles decide for everyone else.
func (b botDiscord) CanManage(ctx context.Context, guildID, userID string) (bool, error) {
	guild, err := parseGuild(guildID)
	if err != nil {
		return false, err
	}
	user, err := snowflake.Parse(userID)
	if err != nil {
		return false, fmt.Errorf("settings: bad user id %q: %w", userID, err)
	}

	g, err := b.rest.GetGuild(guild, false, rest.WithCtx(ctx))
	if err != nil {
		return false, err
	}
	if g.OwnerID == user {
		return true, nil
	}
	member, err := b.rest.GetMember(guild, user, rest.WithCtx(ctx))
	if err != nil {
		// A user who is not in the server manages nothing.
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}

	for _, role := range g.Roles {
		if !grantsManage(role.Permissions) {
			continue
		}
		if role.ID == guild || slices.Contains(member.RoleIDs, role.ID) {
			return true, nil
		}
	}
	return false, nil
}

// ChannelTypes are the channels the bot can announce in: text channels, and
// the announcement channels other servers follow.
var ChannelTypes = []discord.ChannelType{discord.ChannelTypeGuildText, discord.ChannelTypeGuildNews}

// TextChannels lists the guild's ChannelTypes channels by position, the order the
// settings screen shows them in.
func (b botDiscord) TextChannels(ctx context.Context, guildID string) ([]Channel, error) {
	guild, err := parseGuild(guildID)
	if err != nil {
		return nil, err
	}
	channels, err := b.rest.GetGuildChannels(guild, rest.WithCtx(ctx))
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(channels, func(a, b discord.GuildChannel) int {
		return cmp.Compare(a.Position(), b.Position())
	})

	out := make([]Channel, 0, len(channels))
	for _, ch := range channels {
		if !slices.Contains(ChannelTypes, ch.Type()) {
			continue
		}
		out = append(out, Channel{ID: ch.ID().String(), Name: ch.Name()})
	}
	return out, nil
}

// grantsManage is what running /config takes, through @everyone or any of
// the member's roles.
func grantsManage(p discord.Permissions) bool {
	return p.Has(discord.PermissionAdministrator) || p.Has(discord.PermissionManageGuild)
}

// parseGuild turns a guild id into a snowflake, wrapping the parse error so
// a bad id fails with context instead of a bare strconv message.
func parseGuild(guildID string) (snowflake.ID, error) {
	id, err := snowflake.Parse(guildID)
	if err != nil {
		return 0, fmt.Errorf("settings: bad guild id %q: %w", guildID, err)
	}
	return id, nil
}

// isNotFound reports whether a REST error came back 404.
func isNotFound(err error) bool {
	var rErr *rest.Error
	return errors.As(err, &rErr) && rErr.Response != nil && rErr.Response.StatusCode == http.StatusNotFound
}
