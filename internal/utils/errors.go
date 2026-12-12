package utils

import (
	"log/slog"
	"runtime/debug"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
)

func CommandError(logger *slog.Logger, e *handler.CommandEvent, err error) error {
	ctxID, _ := e.Ctx.Value(builder.ContextIdKey).(string)

	logger.Error(
		"An error occurred while handling a command",
		slog.String(string(builder.ContextIdKey), ctxID),
		"err", err,
		"stack", string(debug.Stack()),
	)

	return e.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEphemeral(true).
			WithContentf("Uh-oh! An error occurred, if this persists, please contact support with the following code: %s", ctxID),
	)
}

func ComponentError(logger *slog.Logger, e *handler.ComponentEvent, err error) error {
	ctxID, _ := e.Ctx.Value(builder.ContextIdKey).(string)

	logger.Error(
		"An error occurred while handling a component",
		slog.String(string(builder.ContextIdKey), ctxID),
		"err", err,
		"stack", string(debug.Stack()),
	)

	return e.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEphemeral(true).
			WithContentf("Uh-oh! An error occurred, if this persists, please contact support with the following code: %s", ctxID),
	)
}
