package app

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type Option func(a *App)

func WithConfig(config *env.Config) Option {
	return func(a *App) {
		a.deps.Config = config
	}
}

// WithDuelLibrary hands the app the compiled duel card library.
func WithDuelLibrary(lib *duel.Library) Option {
	return func(a *App) {
		a.deps.DuelLib = lib
	}
}

func WithDatabase(db *models.DB) Option {
	return func(a *App) {
		a.deps.DB = db
	}
}

func WithJobs(client *jobs.Client, workers *river.Workers) Option {
	return func(a *App) {
		a.deps.Jobs = client
		a.deps.Workers = workers
	}
}

func WithWeb() Option {
	return func(a *App) {
		a.enableWeb = true
	}
}
