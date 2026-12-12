package notifications

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

type NotificationsRepository struct {
	app interfaces.App
}

var Repository *NotificationsRepository

func NewNotificationsRepository(app interfaces.App) *NotificationsRepository {
	n := &NotificationsRepository{
		app: app,
	}

	Repository = n

	river.AddWorker(app.Workers(), &sendDmWorker{n: n})        // Some component needs to send a DM
	river.AddWorker(app.Workers(), &cardLevelUpWorker{n: n})   // A card just leveled up
	river.AddWorker(app.Workers(), &playerLevelUpWorker{n: n}) // A player just leveled up

	return n
}
