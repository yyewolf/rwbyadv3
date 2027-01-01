package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/releases"
)

// Start runs the app until Shutdown, or until a part it cannot run without
// fails: the error says which, and the process should exit on it.
func (a *App) Start() error {
	// The monitor runs for the process's lifetime: the error writer needs
	// the database, so it starts here, after main has opened it. The
	// context ends on shutdown, which flushes and drains both.
	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()

	if a.errorHandler != nil {
		a.errorHandler.Start(runCtx, a.deps.DB)
	}
	if a.deps.Monitor != nil {
		go a.deps.Monitor.Run(runCtx)
	}

	// Every module rolls or shows boxes, so each follows the releases.
	if a.deps.DB != nil {
		go releases.Watch(runCtx, a.deps.DB)
	}

	// The bot module opens the gateway; the other modules never do.
	if a.modules.Has(ModuleBot) {
		go func() {
			err := a.deps.Client.OpenGateway(context.TODO())
			if err == nil {
				return
			}

			select {
			case a.errorChannel <- err:
			default:
			}
		}()
	}

	// The web module serves from the start: it must not wait for a
	// gateway that may never open.
	if a.webApp != nil {
		go a.startWeb()
	}

	// The game module alone listens on its own server.
	if a.gameServer != nil {
		go a.startGame()
	}

	// stopMonitors ends the monitor's context, waits with a bound for both
	// loops to drain, and makes one more usage flush and error drain. The
	// app waits for them before returning, so the caller can close the
	// database pool right after.
	stopMonitors := func() {
		cancelRun()

		if a.deps.Monitor != nil {
			waitFor(a.deps.Monitor.Wait)

			flushCtx, cancelFlush := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancelFlush()
			if err := a.deps.Monitor.Flush(flushCtx); err != nil {
				slog.Error("could not flush usage counts", "err", err)
			}
		}

		if a.errorHandler != nil {
			waitFor(a.errorHandler.Wait)
		}
	}

	// Whatever ends the app, everything it runs stops with it.
	var err error
	select {
	case <-a.shutdown:
	case err = <-a.errorChannel:
		slog.Error("An error stopped execution", "error", err)
	}

	a.stopModules()

	// The monitor goes last: canceling the context ends both loops, each of
	// which flushes and drains what it holds with a context of its own. One
	// more flush covers a final flush that failed.
	stopMonitors()

	time.Sleep(2 * time.Second)

	return err
}

// stopModules stops what each module of this process runs.
func (a *App) stopModules() {
	if a.modules.Has(ModuleBot) && a.deps.Client != nil {
		a.deps.Client.Close(context.TODO())
	}

	if a.webApp != nil {
		a.webApp.Stop()
	}

	// The pull feed's timers and goroutines end here; its subscribers'
	// channels close, which ends the stats streams with them.
	if a.deps.Pulls != nil {
		a.deps.Pulls.Stop()
	}

	// The game module alone owns its hub: its websockets are hijacked
	// connections a graceful shutdown would not see, so end its rooms
	// before stopping the listener, as the web app does.
	if a.gameServer != nil {
		a.hub.Stop()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.gameServer.Shutdown(ctx); err != nil {
			slog.Error("could not stop the game server", "err", err)
		}
	}

	// The job client only ever started for the bot module.
	if a.modules.Has(ModuleBot) && a.deps.Jobs != nil {
		if err := a.deps.Jobs.Stop(context.TODO()); err != nil {
			slog.Error("could not stop job queue", "err", err)
		}
	}
}

func (a *App) StartLater() {
	// Every worker is registered by now: New built the commands, which
	// register theirs.
	if err := a.deps.Jobs.Start(context.Background()); err != nil {
		select {
		case a.errorChannel <- err:
		default:
		}
	}
}

func (a *App) startWeb() {
	err := a.webApp.Start()
	if err == nil {
		return
	}

	select {
	case a.errorChannel <- err:
	default:
	}
}

// startGame serves the standalone arena hub until the process ends.
func (a *App) startGame() {
	slog.Info("game hub listening", "addr", a.gameServer.Addr)

	err := a.gameServer.ListenAndServe()
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return
	}

	select {
	case a.errorChannel <- err:
	default:
	}
}

// ErrAppAlreadyClosed is what Shutdown returns once a shutdown is already
// under way.
var ErrAppAlreadyClosed = errors.New("app already closed")

func (a *App) Shutdown() error {
	select {
	case a.shutdown <- struct{}{}:
		return nil
	default:
		return ErrAppAlreadyClosed
	}
}

// waitFor runs f, bounded to ten seconds: the drains finish quickly, and
// the caller closes the database pool when Start returns, so a stuck drain
// must not hold the shutdown forever.
func waitFor(f func()) {
	done := make(chan struct{})
	go func() {
		f()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		slog.Warn("a monitor drain did not finish in time")
	}
}
