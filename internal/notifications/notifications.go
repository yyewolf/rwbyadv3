package notifications

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// notifier is what the workers share to send their messages.
type notifier struct {
	deps *deps.Deps
}

// RegisterWorkers adds the notification workers to the job client. Call once,
// before the client starts.
func RegisterWorkers(deps *deps.Deps) {
	n := &notifier{deps: deps}

	river.AddWorker(deps.Workers, &sendDmWorker{n: n})        // Some component needs to send a DM
	river.AddWorker(deps.Workers, &cardLevelUpWorker{n: n})   // A card just leveled up
	river.AddWorker(deps.Workers, &playerLevelUpWorker{n: n}) // A player just leveled up
}
