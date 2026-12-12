package app

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type Option func(a *App)

func WithConfig(config *env.Config) Option {
	return func(a *App) {
		a.config = config
	}
}

func WithDatabase(db *models.DB) Option {
	return func(a *App) {
		a.db = db
	}
}

func WithJobs(client *jobs.Client, workers *river.Workers) Option {
	return func(a *App) {
		a.jobs = client
		a.workers = workers
	}
}

func WithWeb() Option {
	return func(a *App) {
		a.enableWeb = true
	}
}
