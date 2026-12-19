package activity

import (
	"context"
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerGrimm adds starting a solo Grimm fight from Home, like /grimm
// fight does.
func (h *Handler) registerGrimm(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Post(g, "/grimm", h.startGrimm, requireAuth)
}

type startGrimmInput struct {
	Instance string `query:"instance" maxLength:"64"`
}

type startGrimmOutput struct {
	Body struct {
		ID string `json:"id"`
		// Resumed says the player already had a fight going.
		Resumed bool `json:"resumed"`
	}
}

// startGrimm starts the player's solo Grimm fight, or resumes the one
// going, with the same rules and refusals as /grimm fight. The instance is
// only checked, not used: a solo fight belongs to no guild, so the resolved
// one is dropped.
func (h *Handler) startGrimm(ctx context.Context, in *startGrimmInput) (*startGrimmOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	if _, err := h.guildOf(ctx, in.Instance, playerID); err != nil {
		return nil, err
	}

	e := pve.Current()
	if e == nil {
		return nil, refused("The fights are not ready yet.")
	}

	f, resumed, err := e.StartSolo(ctx, playerID)
	switch {
	case errors.Is(err, pve.ErrNoSelectedCard):
		return nil, refused("Pick a card first: a fight uses your selected card.")
	case errors.Is(err, pve.ErrCardUnavailable), errors.Is(err, pve.ErrNotOpen), errors.Is(err, pve.ErrNoGrimm):
		return nil, refused(pve.Friendly(err))
	case err != nil:
		slog.Error("activity grimm: could not start the fight", "err", err)
		return nil, api.InternalError("could not start the fight")
	}

	out := &startGrimmOutput{}
	out.Body.ID = f.ID.String()
	out.Body.Resumed = resumed
	return out, nil
}
