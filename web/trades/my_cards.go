package trades

import (
	"context"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *TradeApiHandler) MyCards(ctx context.Context, _ *struct{}) (*api.Output[[]*views.Card], error) {
	session := utils.GetSessionFromContext(ctx)
	player := session.Player

	playerCards, err := h.app.Db().PlayerCards(player.ID).
		Where(ant.Eq(&models.Cards.Available, true)).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "failed to fetch player cards")
	}

	return api.OK(views.CardsAs(playerCards, views.Self)), nil
}
