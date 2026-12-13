package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands"
	botEvent "github.com/yyewolf/rwbyadv3/internal/commands/events"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	bus "github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	pve "github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/repo"
	"github.com/yyewolf/rwbyadv3/internal/values"
	"github.com/yyewolf/rwbyadv3/web"
)

type App struct {
	deps *deps.Deps

	// discord stuff
	handler *handler.Mux

	// graceful shutdown
	shutdown     chan struct{}
	errorChannel chan error

	// options
	enableWeb bool
	webApp    *web.WebApp
}

func New(options ...Option) *App {
	var app = &App{
		deps: &deps.Deps{},
	}

	for _, opt := range options {
		opt(app)
	}

	app.deps.Events = bus.New()

	app.handler = handler.New()
	app.handler.Use(builder.Interaction(app.deps))

	discordClient, err := disgo.New(app.deps.Config.Discord.Token,
		bot.WithLogger(discordLogger(slog.Default())),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(gateway.IntentsNonPrivileged),
		),
		bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagGuilds)),
		bot.WithEventListenerFunc(app.OnReady),
		bot.WithEventListenerFunc(botEvent.OnMessage(app.deps)),
		bot.WithEventListeners(app.handler),
	)
	if err != nil {
		slog.Error("could not start discord client", "error", err)
		os.Exit(1)
	}

	app.deps.Client = discordClient

	app.shutdown = make(chan struct{})
	app.errorChannel = make(chan error)

	app.deps.Github, err = repo.NewGithubClient(app.deps.Config)
	if err != nil {
		slog.Error("could not create github client", "error", err)
		os.Exit(1)
	}

	// The duel engine serves the /duel command and its timeout workers.
	if app.deps.DuelLib != nil {
		engine, err := duels.NewEngine(app.deps)
		if err != nil {
			slog.Error("could not build the duel engine", "error", err)
			os.Exit(1)
		}
		duels.RegisterWorkers(engine)

		// The PvE engine serves /grimm and its timeout workers.
		pveEngine, err := pve.NewEngine(app.deps)
		if err != nil {
			slog.Error("could not build the grimm engine", "error", err)
			os.Exit(1)
		}
		pve.RegisterWorkers(pveEngine)

		// Arenas extend PvE fights with the shared boss pool.
		arenas.Install(app.deps)
	}

	if app.enableWeb {
		app.webApp = web.NewWebApp(
			web.WithDeps(app.deps),
		)
	}

	app.registerPeriodicJobs()

	return app
}

func (app *App) OnReady(_ *events.Ready) {
	slog.Info("Bot is ready, registering commands...")

	commands.RegisterCommands(app.deps, app.handler)

	app.loadCommandMentions()

	notifications.NewNotificationsRepository(app.deps)

	app.StartLater()

	// Set status depending on mode :
	switch app.deps.Config.Mode {
	case values.Dev:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - dev"))
	case values.Preprod:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - preprod"))
	case values.Prod:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help"))
	}
}

func (a *App) Handler() *handler.Mux {
	return a.handler
}
