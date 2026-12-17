// Command presence keeps a bare gateway connection alive with a fixed
// "Playing" status:
//
//	go run ./cmd/presence
//
// It authenticates with the bot's own DISCORD_TOKEN from the .env file and
// opens no intents, cache or commands. It must not run while the main bot
// is connected with the same token: the two sessions fight over the bot's
// status.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"

	"github.com/yyewolf/rwbyadv3/internal/env"
)

const status = "Play test @ https://discord.gg/HTQE4zuj2J"

func main() {
	cfg, err := env.Load()
	if err != nil {
		fail(err)
	}
	if cfg.Discord.Token == "" {
		fail(errors.New("DISCORD_TOKEN is not set: add it to your .env file"))
	}

	ctx := context.Background()

	client, err := disgo.New(cfg.Discord.Token,
		bot.WithGatewayConfigOpts(gateway.WithIntents(gateway.IntentsNone)),
		bot.WithEventListenerFunc(onReady),
	)
	if err != nil {
		fail(fmt.Errorf("could not create the discord client: %w", err))
	}

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		if err := client.OpenGateway(ctx); err != nil {
			slog.Error("gateway connection ended", "err", err)
		}
	}()

	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	slog.Info("presence is now running. Press CTRL+C to exit.")
	<-done

	client.Close(ctx)
	<-stopped
}

func onReady(event *events.Ready) {
	slog.Info("connected", "user", event.User.Username)

	if err := event.Client().SetPresence(context.Background(), gateway.WithPlayingActivity(status)); err != nil {
		slog.Error("could not set presence", "err", err)
	}
}

func fail(err error) {
	slog.Error(err.Error())
	os.Exit(1)
}
