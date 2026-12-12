package ping

import (
	"context"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "ping"
	commandDescription = "Pongs!"
)

type pingCommand struct {
	app interfaces.App
}

func PingCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd pingCommand

	cmd.app = app
	river.AddWorker(app.Workers(), &delayedPongWorker{cmd: &cmd})

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				app,
				cmd.HandleCommand,
			))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *pingCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	// Create delayed pong in 5 seconds
	_, err := cmd.app.Jobs().Insert(context.Background(), DelayedPongArgs{UserID: event.User().ID.String()}, &river.InsertOpts{
		ScheduledAt: time.Now().Add(5 * time.Second),
	})
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithContentf("Pong !").
			WithEphemeral(true),
	)
}

// DelayedPongArgs DMs a pong to the user a few seconds after /ping.
type DelayedPongArgs struct {
	UserID string `json:"user_id"`
}

func (DelayedPongArgs) Kind() string { return "delayed_pong" }

type delayedPongWorker struct {
	river.WorkerDefaults[DelayedPongArgs]
	cmd *pingCommand
}

func (w *delayedPongWorker) Work(ctx context.Context, job *river.Job[DelayedPongArgs]) error {
	cmd := w.cmd
	c := cmd.app.Client()

	ch, err := c.Rest.CreateDMChannel(snowflake.MustParse(job.Args.UserID))
	if err != nil {
		return err
	}

	_, err = c.Rest.CreateMessage(ch.ID(), discord.NewMessageCreate().WithContentf("Delayed Pong ! (you used %s)", cmd.app.CommandMention("ping")))

	return err
}
