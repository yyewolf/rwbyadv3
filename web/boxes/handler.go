package boxes

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	discordapi "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/auth"
	"github.com/yyewolf/rwbyadv3/web/auth/discord"
)

// Announcer posts a pull announcement to a Discord channel.
type Announcer interface {
	Announce(ctx context.Context, channelID, text string) error
}

type BoxesApiHandler struct {
	deps *deps.Deps

	// open is the lootbox.Open service; tests swap it for a fake.
	open func(ctx context.Context, db *models.DB, req lootbox.OpenRequest) (*lootbox.OpenResult, error)

	// announce posts the pull announcements.
	announce Announcer
}

// HandleErrorJson logs err and is an internal error showing userMessage.
func HandleErrorJson(err error, userMessage string) error {
	slog.Error(userMessage, "err", err)
	return api.InternalError(userMessage)
}

// operationOption decorates an operation, here to make it require a logged in
// player. The params of a guard are the path parameters a login redirect keeps.
type operationOption = func(o *huma.Operation)

// NewBoxesHandler serves the boxes API under prefix.
func NewBoxesHandler(deps *deps.Deps, humaAPI huma.API, prefix string) {
	g := huma.NewGroup(humaAPI, prefix)

	requireAuth := func(params ...string) operationOption {
		return func(o *huma.Operation) {
			o.Tags = []string{"Boxes"}
			o.Middlewares = huma.Middlewares{auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectBoxes, params...))}
			o.Security = discord.SessionSecurity
		}
	}

	(&BoxesApiHandler{
		deps:     deps,
		open:     lootbox.Open,
		announce: &discordAnnouncer{deps: deps},
	}).register(g, requireAuth)
}

// register adds the routes to g. Tests pass their own guard.
func (h *BoxesApiHandler) register(g huma.API, requireAuth func(params ...string) operationOption) {
	huma.Get(g, "", h.Shelf, requireAuth())
	huma.Get(g, "/intent", h.Intent, requireAuth())
	huma.Post(g, "/open", h.Open, requireAuth())
}

// discordAnnouncer posts pull announcements through the bot client.
type discordAnnouncer struct {
	deps *deps.Deps
}

// Announce posts text with every mention disabled: the text carries a
// username, which must never ping anyone.
func (a *discordAnnouncer) Announce(ctx context.Context, channelID, text string) error {
	id, err := snowflake.Parse(channelID)
	if err != nil {
		return fmt.Errorf("bad announcement channel %q: %w", channelID, err)
	}
	_, err = a.deps.Client.Rest.CreateMessage(id, discordapi.NewMessageCreate().WithContent(text).WithAllowedMentions(&discordapi.AllowedMentions{}))
	return err
}
