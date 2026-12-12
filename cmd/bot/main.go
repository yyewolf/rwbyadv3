package main

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	sloglogrus "github.com/samber/slog-logrus/v2"

	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/app"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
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

	// One pool for the models and the job queue
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, databaseURL.String())
	if err != nil {
		logrus.WithError(err).Fatal("cannot open database pool")
	}

	if err := models.Migrate(ctx, pool); err != nil {
		logrus.WithError(err).Fatal("cannot migrate database")
	}

	if err := jobs.Migrate(ctx, pool); err != nil {
		logrus.WithError(err).Fatal("cannot migrate job queue tables")
	}

	db, err := models.Open(pool, slog.New(sloglogrus.Option{Level: slog.LevelWarn, Logger: logrus.StandardLogger()}.NewLogrusHandler()))
	if err != nil {
		logrus.WithError(err).Fatal("cannot map models")
	}

	cards.ParseCards(appConfig.App.CardsLocation)

	for _, card := range cards.Cards {
		_, err := db.CardTypes.Upsert(ctx, &models.CardType{
			ID:          card.ID,
			Name:        card.Name,
			Categories:  card.Categories,
			SCategories: strings.Join(card.Categories, ","),
		}, ant.OnConflict(&models.CardTypes.ID))
		if err != nil {
			logrus.WithError(err).WithField("card_type", card.ID).Fatal("cannot save card type")
		}
	}

	jobClient, workers, err := jobs.New(pool)
	if err != nil {
		logrus.WithError(err).Fatal("cannot create job queue client")
	}

	app := app.New(
		app.WithConfig(appConfig),
		app.WithWeb(),
		app.WithJobs(jobClient, workers),
		app.WithDatabase(db),
	)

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

	pool.Close()
}
