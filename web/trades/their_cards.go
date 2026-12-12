package trades

import (
	"context"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/landing"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *TradeApiHandler) TheirCards(ctx context.Context, in *PlayerInput) (*api.Output[[]*views.Card], error) {
	player, err := h.app.Db().Players.Find(ctx, in.PlayerID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, landing.APIErrorPage(landing.ErrorNotFound)
		}
		return nil, landing.APIErrorPage(landing.ErrorTrade)
	}

	playerCards, err := h.app.Db().PlayerCards(player.ID).
		Where(ant.Eq(&models.Cards.Available, true)).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return nil, landing.APIErrorPage(landing.ErrorTrade)
	}

	return api.OK(views.CardsAs(playerCards, views.Public)), nil
}
