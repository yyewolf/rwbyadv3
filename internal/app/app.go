package app

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/admin"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/bugtracker"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/comeback"
	"github.com/yyewolf/rwbyadv3/internal/commands"
	botEvent "github.com/yyewolf/rwbyadv3/internal/commands/events"
	tradescmd "github.com/yyewolf/rwbyadv3/internal/commands/trades"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/env"
	bus "github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/live"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/missions"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/topgg"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/web"
)

type App struct {
	deps *deps.Deps

	// modules is the set of modules this process runs: bot, web and/or
	// game. Without any requested, it runs all three.
	modules Modules

	// discord stuff
	handler *handler.Mux
	// commands is built once in New; OnReady only tells Discord about it.
	commands []builder.Command
	// ready runs the first-Ready setup once: Discord sends Ready again on
	// every new session after a reconnect.
	ready sync.Once

	// graceful shutdown
	shutdown     chan struct{}
	errorChannel chan error

	// errorHandler is the wrapped log handler whose error writer the app
	// runs for the process's lifetime; nil (tests) skips it.
	errorHandler *monitor.ErrorHandler

	// web module
	webApp *web.WebApp

	// game module: the hub runs inside the web app when the web module is
	// here too, or on its own listener otherwise.
	hub *live.Hub
	// engines run the turn-based fights: the commands and their timeout
	// workers (bot module), the Activity's Home (web module) and its rooms
	// (game module) all play on them.
	engines    commands.Engines
	gameServer *http.Server

	// sightings notes the servers people play in, for the comeback posts.
	sightings *comeback.Sightings

	// topgg reports the bot to its top.gg page; nil outside prod.
	topgg *topgg.Client
}

func New(options ...Option) *App {
	var app = &App{
		// The game's one random source, seeded from the clock and locked
		// for the many goroutines that roll it.
		deps: &deps.Deps{Rand: lootkit.Locked(rand.NewPCG(uint64(time.Now().UnixNano()), 0))},
		// No WithModules means everything runs here, as before the flag.
		modules: Modules{ModuleBot: true, ModuleWeb: true, ModuleGame: true},
	}

	for _, opt := range options {
		opt(app)
	}

	app.deps.Events = bus.New()

	// Buffered, so a signal or a failure that comes before Start listens is
	// kept instead of dropped.
	app.shutdown = make(chan struct{}, 1)
	app.errorChannel = make(chan error, 1)

	// The Github client serves /bugs (bot commands) and the Github login
	// (web): the game module alone never needs it.
	if app.modules.Has(ModuleBot) || app.modules.Has(ModuleWeb) {
		github, err := bugtracker.NewGithubClient(app.deps.Config)
		if err != nil {
			slog.Error("could not create github client", "error", err)
			os.Exit(1)
		}
		app.deps.Github = github
	}

	// The Discord client: the bot module opens its gateway; the web module
	// only calls its REST API (the logins read the Discord user); the game
	// module edits the arena message through the arenas code. Building it
	// connects nothing.
	if app.modules.Has(ModuleBot) || app.modules.Has(ModuleWeb) || app.modules.Has(ModuleGame) {
		app.handler = handler.New()
		app.handler.Use(builder.Interaction(app.deps))

		app.sightings = comeback.NewSightings(app.deps.DB)
		discordClient, err := disgo.New(app.deps.Config.Discord.Token,
			bot.WithLogger(discordLogger(slog.Default())),
			bot.WithGatewayConfigOpts(
				gateway.WithIntents(gateway.IntentsNonPrivileged),
			),
			bot.WithCacheConfigOpts(cache.WithCaches(cache.FlagGuilds)),
			bot.WithEventListenerFunc(app.OnReady),
			bot.WithEventListenerFunc(botEvent.OnMessage(app.deps, app.sightings)),
			bot.WithEventListenerFunc(botEvent.OnInteraction(app.sightings)),
			bot.WithEventListenerFunc(tradescmd.LegacyListener()),
			bot.WithEventListeners(app.handler),
		)
		if err != nil {
			slog.Error("could not start discord client", "error", err)
			os.Exit(1)
		}

		app.deps.Client = discordClient

		// One trade service for the bot commands and the web handlers; its
		// DMs go out through the Jobs client the bot module starts.
		app.deps.Trades = &trades.Service{
			DB:           app.deps.DB,
			BackpackSize: app.deps.Config.App.BackpackSize,
			Notify:       &tradescmd.DMNotifier{Deps: app.deps},
		}
		app.deps.Market = market.New(market.Deps{
			DB:      app.deps.DB,
			Jobs:    app.deps.Jobs,
			Events:  app.deps.Events,
			Config:  app.deps.Config,
			Discord: app.deps.Client.Rest,
			Footer:  app.deps.Footer,
		})

		// One arena service for the bot's spawns and deadline worker, and
		// the game module's message refresher.
		app.deps.Arenas = arenas.New(arenas.Deps{
			Rand:    app.deps.Rand,
			DB:      app.deps.DB,
			Jobs:    app.deps.Jobs,
			Discord: app.deps.Client.Rest,
		})
	}

	// One of each fight engine, whichever modules run.
	if app.deps.DuelLib != nil {
		app.buildEngines()
	}

	// The bot module owns the rest of Discord: the commands and the job
	// workers. Without it, the process never opens the gateway and never
	// starts the job client.
	if app.modules.Has(ModuleBot) {
		if app.engines.Duels != nil {
			app.engines.Duels.RegisterWorkers(app.deps.Workers)
			app.engines.Grimm.RegisterWorkers(app.deps.Workers)
		}

		// Arenas extend PvE fights with the shared boss pool, and dungeon
		// runs post their result message through a job.
		app.deps.Arenas.RegisterWorkers(app.deps.Workers)
		dungeons.RegisterWorkers(app.deps.Workers, dungeons.Deps{
			DB:      app.deps.DB,
			Jobs:    app.deps.Jobs,
			Discord: app.deps.Client.Rest,
		})

		hunts.RegisterWorkers(app.deps.Workers, hunts.WorkerDeps{
			Service: &hunts.Service{DB: app.deps.DB, Jobs: app.deps.Jobs},
			Arenas:  app.deps.Arenas,
			Discord: app.deps.Client.Rest,
			Color:   app.deps.Config.App.BotColor,
			Mention: app.deps.CommandMention,
		})

		app.deps.Market.RegisterWorkers(app.deps.Workers)
		admin.New(admin.Deps{DB: app.deps.DB}).RegisterWorkers(app.deps.Workers)
		missions.RegisterWorkers(app.deps.Workers, missions.Deps{
			Rand:   app.deps.Rand,
			DB:     app.deps.DB,
			Jobs:   app.deps.Jobs,
			Config: app.deps.Config,
		})

		// The web module sells cards before the gateway is ready, and its
		// DMs go through these.
		notifications.RegisterWorkers(app.deps.Workers, notifications.Deps{
			Rand:    app.deps.Rand,
			DB:      app.deps.DB,
			Config:  app.deps.Config,
			Jobs:    app.deps.Jobs,
			Discord: app.deps.Client.Rest,
		})

		app.topgg = topgg.New(app.deps.Config)
		app.registerPeriodicJobs()
	}

	// The Activity instance client asks Discord where an Activity runs: the
	// arena hub and the settings screen both resolve their guild through
	// it. The web module needs it as much as the game module does.
	if app.modules.Has(ModuleGame) || app.modules.Has(ModuleWeb) {
		cfg := app.deps.Config
		app.deps.Instances = &activities.Client{
			AppID: cfg.Discord.AppID.String(),
			Token: cfg.Discord.Token,
		}
	}

	// The game module owns the arena fights.
	if app.modules.Has(ModuleGame) {
		refresher := arenas.NewRefresher(app.deps.Arenas)
		store := live.NewDBStore(app.deps.DB, app.deps.Rand, app.deps.Instances, app.deps.Config.Mode == env.Dev, app.deps.Jobs, refresher.Schedule)

		hubOptions := live.HubOptions{Logger: slog.Default()}
		if app.engines.Duels != nil {
			hubOptions.Duels = live.NewDuelSource(app.engines.Duels)
			hubOptions.Grimm = live.NewGrimmSource(app.engines.Grimm)
		}
		app.hub = live.NewHub(store, hubOptions)
	}

	// The web module serves the site and API, mounting the game module's
	// hub when it shares the process. Alone, the game module serves the
	// arena socket itself, on the web port.
	if app.modules.Has(ModuleWeb) {
		webOptions := []web.Option{web.WithDeps(app.deps), web.WithGrimm(app.engines.Grimm)}
		if app.hub != nil {
			webOptions = append(webOptions, web.WithHub(app.hub))
		}
		app.webApp = web.NewWebApp(webOptions...)
	} else if app.hub != nil {
		app.gameServer = live.NewStandaloneServer(":"+app.deps.Config.Web.Port, app.hub, app.deps.Config)
	}

	// The command routes go up before the gateway opens, so no interaction
	// arrives at an empty router, and only once: building the commands
	// registers their job workers. Every dependency they read is set above.
	if app.modules.Has(ModuleBot) {
		app.commands = commands.RegisterRoutes(app.deps, app.engines, app.handler)
	}

	return app
}

func (app *App) buildEngines() {
	// The duel engine redraws its public message through Discord when the
	// process has a client; without one, no commands run either, so no
	// message is ever rendered.
	d := duels.Deps{Rand: app.deps.Rand, DB: app.deps.DB, Jobs: app.deps.Jobs, DuelLib: app.deps.DuelLib}
	if app.deps.Client != nil {
		d.Discord = app.deps.Client.Rest
	}
	duelEngine, err := duels.NewEngine(d)
	if err != nil {
		slog.Error("could not build the duel engine", "error", err)
		os.Exit(1)
	}
	grimmEngine, err := pve.NewEngine(pve.Deps{
		Rand:    app.deps.Rand,
		DB:      app.deps.DB,
		Jobs:    app.deps.Jobs,
		DuelLib: app.deps.DuelLib,
	})
	if err != nil {
		slog.Error("could not build the grimm engine", "error", err)
		os.Exit(1)
	}
	app.engines = commands.Engines{Duels: duelEngine, Grimm: grimmEngine}
}

func (app *App) OnReady(_ *events.Ready) {
	app.ready.Do(func() {
		slog.Info("Bot is ready, registering commands...")

		// Sync retries for minutes when Discord is unreachable: it must
		// not hold up the gateway's event loop meanwhile.
		go func() {
			if err := commands.Sync(context.Background(), app.deps, app.commands); err != nil {
				slog.Error("slash commands are not registered with Discord", "err", err)
				return
			}

			if app.topgg != nil {
				if err := app.topgg.PostCommands(context.Background(), commands.Public(app.commands)); err != nil {
					slog.Error("could not post the commands to top.gg", "err", err)
				}
			}
		}()

		app.StartLater()
	})

	// Set status depending on mode :
	switch app.deps.Config.Mode {
	case env.Dev:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - dev"))
	case env.Preprod:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithPlayingActivity("/help for help - preprod"))
	case env.Prod:
		app.deps.Client.SetPresence(context.TODO(), gateway.WithCustomActivity("v3 is out! /play"))
	}
}

func (a *App) Handler() *handler.Mux {
	return a.handler
}
