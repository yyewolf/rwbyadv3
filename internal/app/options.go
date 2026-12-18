package app

import (
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/internal/pulls"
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

// WithMonitor hands the app the usage counter: commands, the Activity API
// and activity launches count through it, and the app runs its flusher.
func WithMonitor(u *monitor.Usage) Option {
	return func(a *App) {
		a.deps.Monitor = u
	}
}

// WithPulls hands the app the public stats feed, built and loaded by the
// caller once the database and the card library are ready. The app stops it
// on shutdown.
func WithPulls(f *pulls.Feed) Option {
	return func(a *App) {
		a.deps.Pulls = f
	}
}

// WithErrorHandler hands the app the wrapped log handler, whose error
// writer the app starts once the database is open and stops with the
// process.
func WithErrorHandler(h *monitor.ErrorHandler) Option {
	return func(a *App) {
		a.errorHandler = h
	}
}
