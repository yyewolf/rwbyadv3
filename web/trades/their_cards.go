package trades

import (
	"github.com/labstack/echo/v5"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/landing"
	"github.com/yyewolf/rwbyadv3/web/views"
)

func (h *TradeApiHandler) TheirCards(app interfaces.App) echo.HandlerFunc {
	return func(c *echo.Context) error {
		player, err := app.Db().Players.Find(c.Request().Context(), c.Param("playerId"))
		if err != nil {
			if models.IsNotFound(err) {
				return landing.APIErrorPage(c, landing.ErrorNotFound)
			}
			return landing.APIErrorPage(c, landing.ErrorTrade)
		}

		playerCards, err := app.Db().PlayerCards(player.ID).
			Where(ant.Eq(&models.Cards.Available, true)).
			IncludeOne(&models.Cards.Type).
			All(c.Request().Context())
		if err != nil {
			return landing.APIErrorPage(c, landing.ErrorTrade)
		}

		return api.SendOK(c, views.CardsAs(playerCards, views.Public))
	}
}
