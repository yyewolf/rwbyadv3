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

// WithModules selects the modules this process runs: bot, web and/or
// game. Without it, the app runs all three, as it did before the
// -modules flag.
func WithModules(m Modules) Option {
	return func(a *App) {
		a.modules = m
	}
}
