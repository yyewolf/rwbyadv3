package trades

import (
	"context"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *TradeApiHandler) TheirCards(ctx context.Context, in *PlayerInput) (*api.Output[[]*TradeCard], error) {
	player, err := h.deps.DB.Players.Find(ctx, in.PlayerID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, tradeError(trades.ErrNoPlayer, "")
		}
		return nil, HandleErrorJson(err, "Failed to fetch the player")
	}
	return h.cardsOf(ctx, player.ID, views.Public)
}
