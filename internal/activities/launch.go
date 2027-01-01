package activities

import (
	"context"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
)

// PlayButtonID is the button that opens the game on Home. Anyone may press
// it: someone without an account lands on the welcome screen. Messages carry
// it, so it must never change.
const PlayButtonID = "/begin/play"

// Responder sends an interaction's response and returns Discord's callback,
// which names the Activity instance a launch opened. rest.Interactions is
// one; tests use a fake.
type Responder interface {
	CreateInteractionResponseWithCallback(interactionID snowflake.ID, interactionToken string, interactionResponse discord.InteractionResponse, opts ...rest.RequestOpt) (*discord.InteractionCallbackResponse, error)
}

// LaunchStore records launches; *models.DB is one.
type LaunchStore interface {
	RecordLaunch(ctx context.Context, l *models.ActivityLaunch) error
}

// Launch answers the interaction by launching the Activity, then records
// where it should land under the instance Discord opened for it. The
// player, the channel and the time come from the interaction; the caller
// sets Kind and, for a trade, TargetID or TradeID.
//
// counts records the launch in usage_counts under its kind; nil skips it.
//
// The launch is recorded after Discord answers, because only its answer
// names the instance. The Activity takes seconds to load, so the row is
// there before it asks. A failed record is logged, not returned: the
// Activity is already launching, and lands on its default view.
func Launch(ctx context.Context, responder Responder, store LaunchStore, counts *monitor.Usage, i discord.Interaction, l models.ActivityLaunch) error {
	cb, err := responder.CreateInteractionResponseWithCallback(i.ID(), i.Token(),
		discord.InteractionResponse{Type: discord.InteractionResponseTypeLaunchActivity},
		rest.WithCtx(ctx))
	if err != nil {
		return err
	}
	counts.Count("activity_launch", l.Kind)

	instanceID := launchedInstance(cb)
	if instanceID == "" {
		slog.Warn("Discord named no activity instance for a launch", "kind", l.Kind)
		return nil
	}

	l.InstanceID = instanceID
	l.PlayerID = i.User().ID.String()
	l.ChannelID = guildChannel(i)
	l.Landed = false
	l.CreatedAt = time.Now()
	if err := store.RecordLaunch(ctx, &l); err != nil {
		slog.Error("error recording an activity launch", "err", err, "kind", l.Kind)
	}
	return nil
}

// launchedInstance is the instance id in a launch's callback, or "".
func launchedInstance(cb *discord.InteractionCallbackResponse) string {
	if cb == nil {
		return ""
	}
	if cb.Resource != nil && cb.Resource.ActivityInstance != nil && cb.Resource.ActivityInstance.ID != "" {
		return cb.Resource.ActivityInstance.ID
	}
	return cb.Interaction.ActivityInstanceID
}

// guildChannel is the channel the interaction ran in, or "" in a DM: a DM
// has no guild, so nothing gets announced there.
func guildChannel(i discord.Interaction) string {
	if i.GuildID() == nil {
		return ""
	}
	return i.Channel().ID().String()
}
