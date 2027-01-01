package app

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/comeback"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/internal/topgg"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// CleanupArgs deletes expired cookies, auth states and Activity launches,
// every day at midnight.
type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "cleanup_db" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	deps *deps.Deps
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	slog.Debug("Starting cleanup job", "at", time.Now())

	if _, err := w.deps.DB.Cookies.
		Where(ant.Lt(&models.Cookies.ExpiresAt, time.Now())).
		Delete(ctx); err != nil {
		return err
	}

	// Activity launches are read within seconds; a day keeps a box launch's
	// announcement channel for its session.
	if _, err := w.deps.DB.PurgeLaunches(ctx, time.Now().Add(-models.LaunchLifetime)); err != nil {
		return err
	}

	// The per-day counters start over: duels, Grimm fights and arenas reward
	// again, and chat pays XP and drops boxes again.
	if _, err := w.deps.DB.PlayerLimits.
		Where(ant.Gt(&models.PlayerLimits.DuelsRewardedToday, 0)).
		Update(ctx, ant.Set(&models.PlayerLimits.DuelsRewardedToday, 0)); err != nil {
		return err
	}
	if _, err := w.deps.DB.PlayerLimits.
		Where(ant.Gt(&models.PlayerLimits.GrimmRewardedToday, 0)).
		Update(ctx, ant.Set(&models.PlayerLimits.GrimmRewardedToday, 0)); err != nil {
		return err
	}
	if _, err := w.deps.DB.PlayerLimits.
		Where(ant.Gt(&models.PlayerLimits.BoxDropsToday, 0)).
		Update(ctx, ant.Set(&models.PlayerLimits.BoxDropsToday, 0)); err != nil {
		return err
	}
	if _, err := w.deps.DB.PlayerLimits.
		Where(ant.Gt(&models.PlayerLimits.ArenasRewardedToday, 0)).
		Update(ctx, ant.Set(&models.PlayerLimits.ArenasRewardedToday, 0)); err != nil {
		return err
	}
	if _, err := w.deps.DB.PlayerLimits.
		Where(ant.Gt(&models.PlayerLimits.ChatXPRewardedToday, 0)).
		Update(ctx, ant.Set(&models.PlayerLimits.ChatXPRewardedToday, 0)); err != nil {
		return err
	}

	_, err := w.deps.DB.AuthStates.
		Where(ant.Lt(&models.AuthStates.ExpiresAt, time.Now())).
		Delete(ctx)
	if err != nil {
		return err
	}

	// Upgrade sessions are only read while they are open and for a while
	// after by stale buttons; a day past closing, drop them.
	_, err = w.deps.DB.CardUpgradeSessions.
		Where(
			ant.Ne(&models.CardUpgradeSessions.Status, models.UpgradeOpen),
			ant.Lt(&models.CardUpgradeSessions.UpdatedAt, time.Now().Add(-24*time.Hour)),
		).
		Delete(ctx)

	return err
}

// RestoreLimitsArgs gives players their dungeons back once the reset time
// has passed, every 10 minutes.
type RestoreLimitsArgs struct{}

func (RestoreLimitsArgs) Kind() string { return "restore_limits" }

type restoreLimitsWorker struct {
	river.WorkerDefaults[RestoreLimitsArgs]
	deps *deps.Deps
}

func (w *restoreLimitsWorker) Work(ctx context.Context, _ *river.Job[RestoreLimitsArgs]) error {
	slog.Debug("Restore limits", "at", time.Now())

	_, err := w.deps.DB.PlayerLimits.
		Where(ant.Lt(&models.PlayerLimits.DungeonsResetAt, time.Now())).
		Update(ctx,
			ant.Set(&models.PlayerLimits.DungeonsResetAt, time.Time{}),
			ant.Set(&models.PlayerLimits.DungeonsLeft, models.MaxDungeons),
		)

	return err
}

// When the periodic jobs run: the daily cleanup and reward counters reset
// at midnight, the rollup follows ten minutes past so the day is over, the
// alt-farming score follows the rollup so the ledger day is closed, the
// dungeon refills and idle-run sweep every 10 minutes, the veteran claims
// and purge every 15 minutes, the badge backfill re-checks once a day, and
// top.gg gets the server count every 30 minutes.
// The rollup and alts schedules pin UTC, so the jobs keep firing at 00:10
// and 00:20 UTC however the host's timezone is set.
const (
	cleanupSchedule    = "0 0 * * *"
	rollupSchedule     = "CRON_TZ=UTC 10 0 * * *"
	altsSchedule       = "CRON_TZ=UTC 20 0 * * *"
	restoreLimitsEvery = 10 * time.Minute
	abandonEvery       = 10 * time.Minute
	veteransEvery      = 15 * time.Minute
	backfillEvery      = 24 * time.Hour
	topggEvery         = 30 * time.Minute
)

// rollupJobArgs pins the day the rollup was scheduled for: yesterday UTC as
// YYYY-MM-DD. The constructor runs at enqueue time, so a job that fails at
// 00:10 and is retried hours later still rolls the same day, instead of
// resolving an empty day again at Work time and skipping the missed one.
func rollupJobArgs() (river.JobArgs, *river.InsertOpts) {
	return monitor.RollupArgs{Day: time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)}, nil
}

func (a *App) registerPeriodicJobs() {
	river.AddWorker(a.deps.Workers, &cleanupWorker{deps: a.deps})
	river.AddWorker(a.deps.Workers, &restoreLimitsWorker{deps: a.deps})
	river.AddWorker(a.deps.Workers, &dungeons.AbandonWorker{Deps: dungeons.Deps{
		DB:   a.deps.DB,
		Jobs: a.deps.Jobs,
	}})
	river.AddWorker(a.deps.Workers, &veterans.JobWorker{Deps: veterans.Deps{
		DB:     a.deps.DB,
		Jobs:   a.deps.Jobs,
		Config: a.deps.Config,
	}})
	river.AddWorker(a.deps.Workers, &badges.BackfillWorker{DB: a.deps.DB})
	river.AddWorker(a.deps.Workers, &monitor.RollupWorker{DB: a.deps.DB})
	river.AddWorker(a.deps.Workers, &monitor.AltsWorker{DB: a.deps.DB})

	river.AddWorker(a.deps.Workers, &comeback.JobWorker{
		DB:        a.deps.DB,
		Discord:   a.deps.Client.Rest,
		Guilds:    a.deps.Client.Caches,
		Sightings: a.sightings,
		Total:     a.deps.Config.Comeback.Total,
	})

	midnight, err := cron.ParseStandard(cleanupSchedule)
	if err != nil {
		slog.Error("invalid cleanup schedule", "err", err)
		os.Exit(1)
	}
	rollup, err := cron.ParseStandard(rollupSchedule)
	if err != nil {
		slog.Error("invalid rollup schedule", "err", err)
		os.Exit(1)
	}
	alts, err := cron.ParseStandard(altsSchedule)
	if err != nil {
		slog.Error("invalid alts schedule", "err", err)
		os.Exit(1)
	}

	a.deps.Jobs.PeriodicJobs().AddMany([]*river.PeriodicJob{
		river.NewPeriodicJob(midnight, func() (river.JobArgs, *river.InsertOpts) {
			return CleanupArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "cleanup_db"}),
		river.NewPeriodicJob(rollup, rollupJobArgs, &river.PeriodicJobOpts{ID: "monitor_rollup"}),
		river.NewPeriodicJob(alts, func() (river.JobArgs, *river.InsertOpts) {
			return monitor.AltsArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "monitor_alts"}),
		river.NewPeriodicJob(river.PeriodicInterval(restoreLimitsEvery), func() (river.JobArgs, *river.InsertOpts) {
			return RestoreLimitsArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "restore_limits", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(abandonEvery), func() (river.JobArgs, *river.InsertOpts) {
			return dungeons.AbandonArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "dungeon_abandon", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(veteransEvery), func() (river.JobArgs, *river.InsertOpts) {
			return veterans.JobArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "veterans", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(backfillEvery), func() (river.JobArgs, *river.InsertOpts) {
			return badges.BackfillArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "badges_backfill", RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(hunts.TickEvery), func() (river.JobArgs, *river.InsertOpts) {
			return hunts.TickArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "hunt_tick", RunOnStart: true}),
	})

	if perDay := a.deps.Config.Comeback.PerDay; perDay > 0 {
		// Not on start: a string of restarts must not speed up the posts.
		a.deps.Jobs.PeriodicJobs().Add(river.NewPeriodicJob(river.PeriodicInterval(comeback.Every(perDay)), func() (river.JobArgs, *river.InsertOpts) {
			return comeback.JobArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "comeback"}))
	}

	// Only the production bot has a top.gg page.
	if a.topgg != nil {
		river.AddWorker(a.deps.Workers, &topgg.MetricsWorker{Client: a.topgg, Guilds: a.deps.Client.Caches})
		a.deps.Jobs.PeriodicJobs().Add(river.NewPeriodicJob(river.PeriodicInterval(topggEvery), func() (river.JobArgs, *river.InsertOpts) {
			return topgg.MetricsArgs{}, nil
		}, &river.PeriodicJobOpts{ID: "topgg_metrics", RunOnStart: true}))
	}
}
