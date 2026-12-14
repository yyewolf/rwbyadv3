package trades

import (
	"log/slog"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/activities"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	componentIdOpen = "/trades/{trade_id}/open"

	// Custom ids of the buttons on DMs sent before trades moved to the
	// Activity. They are bare ids, without a leading slash, so the handler
	// router drops them: LegacyListener answers them before it.
	legacyIdAccept  = "accept_trade"
	legacyIdDecline = "decline_trade"

	legacyNotice = "Trades are now handled in the Activity. Use `/trades`."
)

func openCustomID(t *models.Trade) string {
	return "/trades/" + t.ID.String() + "/open"
}

func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}

// Open handles the offer DM's button: it points the Activity at that offer.
func (cmd *tradesCommand) Open(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	id, err := uuid.Parse(event.Vars["trade_id"])
	if err != nil {
		return event.CreateMessage(ephemeral("This offer could not be found."))
	}
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, event.ComponentInteraction,
		models.ActivityLaunch{Kind: models.LaunchTrade, TradeID: &id})
}

// legacyReply says whether a custom id belongs to an old trade DM button,
// and the notice to answer it with.
func legacyReply(customID string) (string, bool) {
	switch customID {
	case legacyIdAccept, legacyIdDecline:
		return legacyNotice, true
	}
	return "", false
}

// LegacyListener answers the accept and decline buttons of old trade DMs. It
// is an event listener, not a route, because bare custom ids never reach the
// router.
func LegacyListener() func(*events.ComponentInteractionCreate) {
	return func(event *events.ComponentInteractionCreate) {
		notice, ok := legacyReply(event.Data.CustomID())
		if !ok {
			return
		}
		if err := event.CreateMessage(ephemeral(notice)); err != nil {
			slog.Warn("legacy trade button: could not reply", "err", err)
		}
	}
}
