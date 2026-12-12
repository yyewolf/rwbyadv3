package app

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/ent"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
)

type Option func(a *App)

func WithConfig(config *env.Config) Option {
	return func(a *App) {
		a.config = config
	}
}

func WithDatabase(entClient *ent.Client) Option {
	return func(a *App) {
		a.entClient = entClient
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
