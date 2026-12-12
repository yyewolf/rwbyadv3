package trades

import (
	"github.com/labstack/echo/v5"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *TradeApiHandler) MyCards(app interfaces.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		session := utils.GetSessionFromContext(c)
		player := session.Player

		playerCards, err := app.Db().PlayerCards(player.ID).
			Where(ant.Eq(&models.Cards.Available, true)).
			IncludeOne(&models.Cards.Type).
			All(c.Request().Context())
		if err != nil {
			return HandleErrorJson(c, err, "failed to fetch player cards")
		}

		return api.SendOK(c, views.CardsAs(playerCards, views.Self))
	}
}
