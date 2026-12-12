package notifications

import (
	"context"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// SendDmArgs sends a direct message to a player. Components travel apart
// from the message because they only decode through UnmarshalComponent.
type SendDmArgs struct {
	PlayerID   string                       `json:"player_id"`
	Message    discord.MessageCreate        `json:"message"`
	Components []discord.UnmarshalComponent `json:"components,omitempty"`
}

func (SendDmArgs) Kind() string { return "send_dm" }

func UnmarshalComponents(components []discord.UnmarshalComponent) []discord.LayoutComponent {
	containerComponents := make([]discord.LayoutComponent, len(components))
	for i := range components {
		containerComponents[i] = components[i].Component.(discord.LayoutComponent)
	}
	return containerComponents
}

func MarshalComponents(components []discord.LayoutComponent) []discord.UnmarshalComponent {
	unmarshalComponents := make([]discord.UnmarshalComponent, len(components))
	for i := range components {
		unmarshalComponents[i] = discord.UnmarshalComponent{
			Component: components[i],
		}
	}
	return unmarshalComponents
}

func DispatchDm(app interfaces.App, p *models.Player, m discord.MessageCreate, components ...discord.UnmarshalComponent) {
	dispatchDm(context.Background(), app, p.ID, m, components...)
}

func dispatchDm(ctx context.Context, app interfaces.App, playerID string, m discord.MessageCreate, components ...discord.UnmarshalComponent) {
	_, err := app.Jobs().Insert(ctx, SendDmArgs{
		PlayerID:   playerID,
		Message:    m,
		Components: components,
	}, nil)
	if err != nil {
		logrus.WithError(err).WithField("player_id", playerID).Error("could not queue DM")
	}
}

type sendDmWorker struct {
	river.WorkerDefaults[SendDmArgs]
	n *NotificationsRepository
}

func (w *sendDmWorker) Work(ctx context.Context, job *river.Job[SendDmArgs]) error {
	// TODO : Add check for DMs, GuildChannels, and if the user wants the notification at all
	c := w.n.app.Client()

	ch, err := c.Rest.CreateDMChannel(snowflake.MustParse(job.Args.PlayerID))
	if err != nil {
		return err
	}

	msg := job.Args.Message
	if len(job.Args.Components) > 0 {
		msg.Components = UnmarshalComponents(job.Args.Components)
	}

	_, err = c.Rest.CreateMessage(ch.ID(), msg)
	if err != nil {
		logrus.WithError(err).WithField("channel_id", ch.ID()).Error("Failed to send DM message")
		return err
	}

	return nil
}
