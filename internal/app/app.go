package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands"
	botEvent "github.com/yyewolf/rwbyadv3/internal/commands/events"
	"github.com/yyewolf/rwbyadv3/internal/env"
	bus "github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/repo"
	"github.com/yyewolf/rwbyadv3/internal/values"
	"github.com/yyewolf/rwbyadv3/web"
)

type App struct {
	config *env.Config

	// db stuff
	db *models.DB

	// discord stuff
	handler *handler.Mux
	client  *bot.Client

	// github stuff
	github *repo.GithubClient

	// jobs stuff
	events  *bus.Bus
	jobs    *jobs.Client
	workers *river.Workers

	// command mentions
	commandMentions map[string]string

	// graceful shutdown
	shutdown     chan struct{}
	errorChannel chan error

	// options
	enableWeb bool
	webApp    *web.WebApp

	// cache
	usr *discord.OAuth2User
}

func New(options ...Option) interfaces.App {
	var app = &App{}

	for _, opt := range options {
		opt(app)
	}

	app.events = bus.New()

	app.handler = handler.New()
	app.handler.Use(builder.Interaction(app))

	discordClient, err := disgo.New(app.config.Discord.Token,
		bot.WithLogger(slog.Default()),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(gateway.IntentsNonPrivileged),
		),
		bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagGuilds)),
		bot.WithEventListenerFunc(app.OnReady),
		bot.WithEventListenerFunc(botEvent.OnMessage(app)),
		bot.WithEventListeners(app.handler),
	)
	if err != nil {
		slog.Error("could not start discord client", "error", err)
		os.Exit(1)
	}

	app.client = discordClient

	app.shutdown = make(chan struct{})
	app.errorChannel = make(chan error)

	app.github, err = repo.NewGithubClient(app.config)
	if err != nil {
		slog.Error("could not create github client", "error", err)
		os.Exit(1)
	}

	if app.enableWeb {
		app.webApp = web.NewWebApp(
			web.WithApp(app),
		)
	}

	app.registerPeriodicJobs()

	return app
}

func (app *App) OnReady(_ *events.Ready) {
	slog.Info("Bot is ready, registering commands...")

	commands.RegisterCommands(app)

	app.loadCommandMentions()

	notifications.NewNotificationsRepository(app)

	app.StartLater()

	// Set status depending on mode :
	switch app.config.Mode {
	case values.Dev:
		app.client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - dev"))
	case values.Preprod:
		app.client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - preprod"))
	case values.Prod:
		app.client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help"))
	}
}

func (a *App) Client() *bot.Client {
	return a.client
}

func (a *App) Db() *models.DB {
	return a.db
}

func (a *App) Handler() *handler.Mux {
	return a.handler
}

func (a *App) Config() *env.Config {
	return a.config
}

func (a *App) Github() *repo.GithubClient {
	return a.github
}

func (a *App) Events() *bus.Bus {
	return a.events
}

func (a *App) Jobs() *jobs.Client {
	return a.jobs
}

func (a *App) Workers() *river.Workers {
	return a.workers
}

func (a *App) CommandMention(c string) string {
	return a.commandMentions[c]
}
