package app

import (
	"context"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/ent/authstate"
	"github.com/yyewolf/rwbyadv3/ent/cookie"
	"github.com/yyewolf/rwbyadv3/ent/playerlimit"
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

	if _, err := w.app.entClient.Cookie.Delete().
		Where(cookie.ExpiresAtLT(time.Now())).
		Exec(ctx); err != nil {
		return err
	}

	_, err := w.app.entClient.AuthState.Delete().
		Where(authstate.ExpiresAtLT(time.Now())).
		Exec(ctx)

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

	return w.app.entClient.PlayerLimit.Update().
		Where(playerlimit.DungeonsResetAtLT(time.Now())).
		SetDungeonsResetAt(time.Time{}).
		SetDungeonsLeft(3).
		Exec(ctx)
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
