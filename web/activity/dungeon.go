package activity

import (
	"context"
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/commands/dungeons"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerDungeon adds starting a real dungeon run from Home, like
// /dungeons does.
func (h *Handler) registerDungeon(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Post(g, "/dungeon", h.enterDungeon, requireAuth)
}

type enterDungeonInput struct {
	Instance string `query:"instance" maxLength:"64"`
	Body     struct {
		// Channel is where the Activity runs; the run remembers it.
		Channel string `json:"channel,omitempty" maxLength:"32"`
	}
}

type enterDungeonOutput struct {
	Body struct {
		ID string `json:"id"`
		// Resumed says the player already had a run going: no use was
		// spent.
		Resumed bool `json:"resumed"`
	}
}

// enterDungeon starts the player's dungeon run in the instance's guild, or
// resumes the one going, spending a use like /dungeons.
func (h *Handler) enterDungeon(ctx context.Context, in *enterDungeonInput) (*enterDungeonOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	guildID, err := h.guildOf(ctx, in.Instance, playerID)
	if err != nil {
		return nil, err
	}

	run, resumed, err := dungeons.EnterRun(ctx, h.deps.DB, playerID, guildID, in.Body.Channel, dungeons.ResetWindow(h.deps.Config.Mode))
	switch {
	case errors.Is(err, dungeons.ErrNoCard):
		return nil, refused("Pick a card first: a run fights with your selected card.")
	case errors.Is(err, dungeons.ErrNoUses):
		return nil, refused("You have no dungeon runs left for now.")
	case err != nil:
		slog.Error("activity dungeon: could not enter the run", "err", err)
		return nil, api.InternalError("could not start the run")
	}

	out := &enterDungeonOutput{}
	out.Body.ID = run.ID.String()
	out.Body.Resumed = resumed
	return out, nil
}
