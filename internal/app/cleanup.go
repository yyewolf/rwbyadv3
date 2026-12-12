package app

import (
	"context"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// CleanupArgs deletes expired cookies and auth states, every day at midnight.
type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "cleanup_db" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	app *App
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	logrus.WithField("at", time.Now()).Debug("Starting cleanup job")

	if _, err := w.app.db.Cookies.
		Where(ant.Lt(&models.Cookies.ExpiresAt, time.Now())).
		Delete(ctx); err != nil {
		return err
	}

	_, err := w.app.db.AuthStates.
		Where(ant.Lt(&models.AuthStates.ExpiresAt, time.Now())).
		Delete(ctx)

	return err
}

// RestoreLimitsArgs gives players their dungeons back once the reset time
// has passed, every 10 minutes.
type RestoreLimitsArgs struct{}

func (RestoreLimitsArgs) Kind() string { return "restore_limits" }

type restoreLimitsWorker struct {
	river.WorkerDefaults[RestoreLimitsArgs]
	app *App
}

func (w *restoreLimitsWorker) Work(ctx context.Context, _ *river.Job[RestoreLimitsArgs]) error {
	logrus.WithField("at", time.Now()).Debug("Restore limits")

	_, err := w.app.db.PlayerLimits.
		Where(ant.Lt(&models.PlayerLimits.DungeonsResetAt, time.Now())).
		Update(ctx,
			ant.Set(&models.PlayerLimits.DungeonsResetAt, time.Time{}),
			ant.Set(&models.PlayerLimits.DungeonsLeft, 3),
		)

	return err
}

func (a *App) registerPeriodicJobs() {
	river.AddWorker(a.workers, &cleanupWorker{app: a})
	river.AddWorker(a.workers, &restoreLimitsWorker{app: a})

	midnight, err := cron.ParseStandard("0 0 * * *")
	if err != nil {
		logrus.WithError(err).Fatal("invalid cleanup schedule")
	}

	a.jobs.PeriodicJobs().AddMany([]*river.PeriodicJob{
		river.NewPeriodicJob(midnight, func() (river.JobArgs, *river.InsertOpts) {
			return CleanupArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "cleanup_db"}),
		river.NewPeriodicJob(river.PeriodicInterval(10*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return RestoreLimitsArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "restore_limits", RunOnStart: true}),
	})
}
