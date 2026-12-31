package builder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
)

type ContextKey string

var ContextIdKey ContextKey = "context_id"

func Interaction(deps *deps.Deps) handler.Middleware {
	return func(next handler.Handler) handler.Handler {
		return func(e *handler.InteractionEvent) error {
			ctxID := uuid.New().String()
			e.Ctx = context.WithValue(e.Ctx, ContextIdKey, ctxID)

			path := interactionPath(e)
			deps.Monitor.Count("command", monitor.NormalizePath(path))
			deps.Monitor.Seen(e.User().ID.String())

			logger := e.Client().Logger.With(
				slog.String(string(ContextIdKey), ctxID),
				slog.String("user_id", e.User().ID.String()),
				slog.String("path", path),
			)

			if player := suspended(e.Ctx, deps.DB, e.User().ID.String()); player != nil {
				logger.Info("interaction refused: the player is suspended")
				if e.Type() == discord.InteractionTypeAutocomplete {
					return nil // no message can answer an autocomplete
				}
				if err := e.Respond(discord.InteractionResponseTypeCreateMessage,
					discord.NewMessageCreate().
						WithEphemeral(true).
						WithContentf("%s If you think this is a mistake, ask on the support server: https://discord.gg/HTQE4zuj2J",
							player.SuspendedFor(func(t time.Time) string { return fmt.Sprintf("<t:%d:f>", t.Unix()) }))); err != nil {
					logger.Error("failed to respond", slog.Any("err", err))
				}
				return nil
			}

			start := time.Now()

			err := func() (err error) {
				defer func() {
					if r := recover(); r != nil {
						logger.Error("interaction panicked",
							slog.Any("err", r),
							slog.String("stack", string(debug.Stack())),
						)
						if respErr := e.Respond(discord.InteractionResponseTypeCreateMessage,
							discord.NewMessageCreate().
								WithEphemeral(true).
								WithContentf("Uh-oh! An error occurred, if this persists, please contact support with the following code: %s", ctxID)); respErr != nil {
							logger.Error("failed to respond", slog.Any("err", respErr))
						}
					}
				}()

				return next(e)
			}()

			logger.Info("interaction handled", slog.Duration("duration", time.Since(start)))

			if err == nil {
				return nil
			}
			if errors.Is(err, models.ErrNoPlayer) {
				if respErr := e.Respond(discord.InteractionResponseTypeCreateMessage,
					discord.NewMessageCreate().
						WithContentf("You have no account yet. Use %s to start, or %s to open the game.", deps.CommandMention("begin"), deps.CommandMention("play")).
						WithEphemeral(true)); respErr != nil {
					logger.Error("failed to respond", slog.Any("err", respErr))
				}
				return nil
			}

			logger.Error("interaction failed", slog.Any("err", err), slog.String("stack", string(debug.Stack())))
			if respErr := e.Respond(discord.InteractionResponseTypeCreateMessage,
				discord.NewMessageCreate().
					WithEphemeral(true).
					WithContentf("Uh-oh! An error occurred, if this persists, please contact support with the following code: %s", ctxID)); respErr != nil {
				logger.Error("failed to respond", slog.Any("err", respErr))
			}
			return nil
		}
	}
}

// suspended is the player behind an interaction when an admin suspended them,
// nil otherwise. A failed read lets them through: the command reads the
// player again and reports its own error.
func suspended(ctx context.Context, db *models.DB, userID string) *models.Player {
	if db == nil {
		return nil
	}
	player, err := db.Players.Find(ctx, userID)
	if err != nil || !player.Suspended(time.Now()) {
		return nil
	}
	return player
}

func interactionPath(e *handler.InteractionEvent) string {
	switch i := e.Interaction.(type) {
	case discord.ApplicationCommandInteraction:
		if sci, ok := i.Data.(discord.SlashCommandInteractionData); ok {
			return sci.CommandPath()
		}
		return "/" + i.Data.CommandName()
	case discord.ComponentInteraction:
		return i.Data.CustomID()
	case discord.ModalSubmitInteraction:
		return i.Data.CustomID
	case discord.AutocompleteInteraction:
		return i.Data.CommandPath()
	}
	return ""
}
