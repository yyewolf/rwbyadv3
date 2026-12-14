package trades

import (
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	componentIdOpen = "/trades/{trade_id}/open"

	// Custom ids of the buttons on DMs sent before trades moved to the
	// Activity. They are bare ids, without a leading slash.
	componentIdLegacyAccept  = "/accept_trade"
	componentIdLegacyDecline = "/decline_trade"

	legacyNotice = "Trades are now handled in the Activity — use `/trades`."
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
	if err := cmd.deps.Trades.SetIntent(event.Ctx, event.User().ID.String(), nil, &id); err != nil {
		return err
	}
	return event.LaunchActivity()
}

// Legacy answers the accept and decline buttons of old trade DMs.
func (cmd *tradesCommand) Legacy(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	return event.CreateMessage(ephemeral(legacyNotice))
}
