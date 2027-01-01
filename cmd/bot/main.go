package main

import (
	"context"
	"flag"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/app"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/internal/pulls"
	"github.com/yyewolf/rwbyadv3/internal/releases"
)

func main() {
	// -modules picks what this process runs: the bot (gateway, commands,
	// job workers), the web app, the arena fight hub, or any combination,
	// comma-separated. The default runs all three in one process.
	modulesFlag := flag.String("modules", "bot,web,game", "comma-separated modules to run: bot, web, game")
	flag.Parse()

	modules, err := app.ParseModules(*modulesFlag)
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}

	cfg, err := env.Load()
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}

	// The logger is wrapped before anything logs: warn and error records
	// queue for the error writer from here on, and Start writes them once
	// the database is open.
	errHandler := monitor.NewErrorHandler(
		slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel()}),
	)
	slog.SetDefault(slog.New(errHandler))

	slog.Info("environment loaded", "mode", cfg.Mode)

	appConfig := env.Get()

	databaseURL := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(appConfig.Database.User, appConfig.Database.Pass),
		Host:     appConfig.Database.Host + ":" + appConfig.Database.Port,
		Path:     "/" + appConfig.Database.Database,
		RawQuery: "sslmode=disable",
	}

	// One pool for the models and the job queue
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, databaseURL.String())
	if err != nil {
		slog.Error("cannot open database pool", "err", err)
		os.Exit(1)
	}

	if err := models.Migrate(ctx, pool); err != nil {
		slog.Error("cannot migrate database", "err", err)
		os.Exit(1)
	}

	if err := jobs.Migrate(ctx, pool); err != nil {
		slog.Error("cannot migrate job queue tables", "err", err)
		os.Exit(1)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		slog.Error("cannot map models", "err", err)
		os.Exit(1)
	}

	cards.ParseCards(appConfig.App.CardsLocation)

	if err := cards.CheckImages(cards.Cards); err != nil {
		slog.Error("Card images missing", "err", err)
		os.Exit(1)
	}

	if err := duel.Check(cards.Cards, duel.DefaultRules()); err != nil {
		slog.Error("Card check failed", "err", err)
		os.Exit(1)
	}

	// The cards released since their files were written, before any box opens.
	if err := releases.Load(ctx, db); err != nil {
		slog.Error("cannot load the released cards", "err", err)
		os.Exit(1)
	}

	// One compiled library serves every fight.
	duelLib, err := duel.NewLibrary(cards.Cards, duel.DefaultRules())
	if err != nil {
		slog.Error("Card library failed to compile", "err", err)
		os.Exit(1)
	}

	for _, card := range cards.Cards {
		_, err := db.CardTypes.Upsert(ctx, &models.CardType{
			ID:          card.ID,
			Name:        card.Name,
			Categories:  card.Categories,
			SCategories: strings.Join(card.Categories, ","),
			Credits:     card.Credits,
		}, ant.OnConflict(&models.CardTypes.ID))
		if err != nil {
			slog.Error("cannot save card type", "err", err, "card_type", card.ID)
			os.Exit(1)
		}
	}

	jobClient, workers, err := jobs.New(pool)
	if err != nil {
		slog.Error("cannot create job queue client", "err", err)
		os.Exit(1)
	}

	// The public stats feed reads the ledger once, now that the database
	// and the card library are ready. A failure is logged and the bot goes
	// on: the page starts empty instead.
	pullsFeed := pulls.NewFeed(db, pulls.WithSecret(appConfig.Discord.Token))
	if err := pullsFeed.Load(ctx); err != nil {
		slog.Error("could not load the pull feed", "err", err)
	}

	app := app.New(
		app.WithConfig(appConfig),
		app.WithModules(modules),
		app.WithJobs(jobClient, workers),
		app.WithDatabase(db),
		app.WithDuelLibrary(duelLib),
		app.WithMonitor(monitor.NewUsage(db)),
		app.WithPulls(pullsFeed),
		app.WithErrorHandler(errHandler),
	)

	stopped := make(chan error, 1)
	go func() { stopped <- app.Start() }()

	// Listen for CTRL+C
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	slog.Info("Bot is now running. Press CTRL+C to exit.")

	select {
	case <-done:
		app.Shutdown()
		err = <-stopped // let running jobs finish before closing the database
	case err = <-stopped:
	}

	pool.Close()

	// A failed gateway or listener ends the process, so whatever runs it
	// starts a new one instead of keeping a bot that answers nobody.
	if err != nil {
		os.Exit(1)
	}
}
