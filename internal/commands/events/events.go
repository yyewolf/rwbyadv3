package events

import (
	"context"
	"time"

	"github.com/disgoorg/disgo/events"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/rates"
	"golang.org/x/time/rate"
)

func getRate(userId string) *rate.Sometimes {
	val, found := rates.XpRateCache.Get(userId)
	if !found {
		r := &rate.Sometimes{
			Interval: 1 * time.Second,
		}
		rates.XpRateCache.Set(userId, r, 0)
		return r
	}
	return val.(*rate.Sometimes)
}

func OnMessage(app interfaces.App) func(event *events.MessageCreate) {
	return func(event *events.MessageCreate) {
		if event.Message.Author.ID == app.Client().ApplicationID {
			return
		}

		rateLimiter := getRate(event.Message.Author.ID.String())

		rateLimiter.Do(func() {
			ctx, err := builder.GetContext(
				context.Background(),
				app,
				event.Message.Author.ID,
				builder.WithPlayer(),
				builder.WithPlayerSelectedCard(),
			)
			if err != nil {
				return
			}

			currentPlayer := ctx.Value(builder.NewPlayerKey).(*models.Player)

			if currentPlayer.SelectedCard == nil {
				// Don't do XP cause no cards are selected
				return
			}

			db := app.Db()
			card := currentPlayer.SelectedCard

			experience := card.GetXPReward(3, false)
			cardLevelUp := card.GiveXP(experience)

			_, err = db.Cards.UpdateMany(ctx, []*models.Card{card},
				ant.F(&models.Cards.ExperiencePoints),
				ant.F(&models.Cards.ExperiencePointsThreshold),
				ant.F(&models.Cards.Level),
			)
			if err != nil {
				logrus.WithError(err).WithField("card_id", card.ID).Error("could not save card xp")
				return
			}

			if cardLevelUp {
				notifications.DispatchCardLevelUp(app, currentPlayer, card)
			}

			levelBefore := currentPlayer.Level
			playerLevelUp := currentPlayer.GiveXP(1)

			_, err = db.Players.UpdateMany(ctx, []*models.Player{currentPlayer},
				ant.F(&models.Players.ExperiencePoints),
				ant.F(&models.Players.ExperiencePointsThreshold),
				ant.F(&models.Players.Level),
			)
			if err != nil {
				logrus.WithError(err).WithField("user_id", currentPlayer.ID).Error("could not save player xp")
				return
			}

			if playerLevelUp {
				notifications.DispatchPlayerLevelUp(app, currentPlayer, levelBefore)
			}

			// add debug log
			logrus.WithFields(logrus.Fields{
				"user_id":   event.Message.Author.ID,
				"xp":        experience,
				"level":     currentPlayer.Level,
				"card":      currentPlayer.SelectedCard.ID,
				"cardxp":    currentPlayer.SelectedCard.ExperiencePoints,
				"cardlevel": currentPlayer.SelectedCard.Level,
			}).Debug("semi-passive xp gain")
		})
	}
}
