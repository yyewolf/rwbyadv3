package main

import (
	"context"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/lib/pq"

	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/ent"
	"github.com/yyewolf/rwbyadv3/ent/cardtype"
	"github.com/yyewolf/rwbyadv3/internal/app"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/hooks"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
)

func main() {
	env.Load()
	appConfig := env.Get()

	databaseURL := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(appConfig.Database.User, appConfig.Database.Pass),
		Host:     appConfig.Database.Host + ":" + appConfig.Database.Port,
		Path:     "/" + appConfig.Database.Database,
		RawQuery: "sslmode=disable",
	}

	entClient, err := ent.Open("postgres", databaseURL.String())
	if err != nil {
		logrus.
			WithError(err).
			Fatal("cannot open ent client")
	}

	cards.ParseCards(appConfig.App.CardsLocation)

	for _, card := range cards.Cards {
		entClient.CardType.Create().
			SetID(card.ID).
			SetName(card.Name).
			SetCategories(card.Categories).
			SetSCategories(strings.Join(card.Categories, ",")).
			OnConflictColumns(cardtype.FieldID).
			UpdateNewValues().
			Exec(context.Background())
	}

	// Job queue (River), on the same database
	pool, err := pgxpool.New(context.Background(), databaseURL.String())
	if err != nil {
		logrus.WithError(err).Fatal("cannot open database pool")
	}

	if err := jobs.Migrate(context.Background(), pool); err != nil {
		logrus.WithError(err).Fatal("cannot migrate job queue tables")
	}

	jobClient, workers, err := jobs.New(pool)
	if err != nil {
		logrus.WithError(err).Fatal("cannot create job queue client")
	}

	app := app.New(
		app.WithConfig(appConfig),
		app.WithWeb(),
		app.WithJobs(jobClient, workers),
		app.WithDatabase(entClient),
	)

	hooks.RegisterHooks(app)

	stopped := make(chan struct{})
	go func() {
		app.Start()
		close(stopped)
	}()

	// Listen for CTRL+C
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	logrus.Info("Bot is now running. Press CTRL+C to exit.")
	<-done // Will block here until user hits ctrl+c

	app.Shutdown()
	<-stopped // let running jobs finish before closing the database

	entClient.Close()
	pool.Close()
}
