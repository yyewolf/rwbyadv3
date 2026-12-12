package notifications

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

type NotificationsRepository struct {
	deps *deps.Deps
}

var Repository *NotificationsRepository

func NewNotificationsRepository(deps *deps.Deps) *NotificationsRepository {
	n := &NotificationsRepository{
		deps: deps,
	}

	Repository = n

	river.AddWorker(deps.Workers, &sendDmWorker{n: n})        // Some component needs to send a DM
	river.AddWorker(deps.Workers, &cardLevelUpWorker{n: n})   // A card just leveled up
	river.AddWorker(deps.Workers, &playerLevelUpWorker{n: n}) // A player just leveled up

	return n
}
