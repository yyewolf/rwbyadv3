package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/values"
)

func (a *App) Start() {
	go func() {
		err := a.client.OpenGateway(context.TODO())
		if err == nil {
			return
		}

		select {
		case a.errorChannel <- err:
			slog.Error("An error stopped execution", "error", err)
		default:
		}
	}()

	select {
	case <-a.shutdown:
		if a.client != nil {
			a.client.Close(context.TODO())
		}
		if a.enableWeb && a.webApp != nil {
			a.webApp.Stop()
		}

		if err := a.jobs.Stop(context.TODO()); err != nil {
			slog.Error("could not stop job queue", "err", err)
		}
	case err := <-a.errorChannel:
		slog.Error("An error stopped execution", "error", err)
	}

	time.Sleep(2 * time.Second)
}

func (a *App) StartLater() {
	// Every worker is registered by now (commands register theirs on ready)
	if err := a.jobs.Start(context.Background()); err != nil {
		select {
		case a.errorChannel <- err:
		default:
		}
	}

	if a.enableWeb {
		go func() {
			err := a.webApp.Start()
			if err == nil {
				return
			}

			select {
			case a.errorChannel <- err:
				slog.Error("An error stopped execution", "error", err)
			default:
			}
		}()
	}
}

func (a *App) Shutdown() error {
	select {
	case a.shutdown <- struct{}{}:
		return nil
	default:
		return values.ErrAppAlreadyClosed
	}
}
