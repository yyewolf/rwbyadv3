package trades

import (
	"github.com/disgoorg/disgo/handler"
)

// Start sets the trade intent and launches the Activity: on the target's
// offer form when a player is given, on the inbox otherwise.
func (cmd *tradesCommand) Start(event *handler.CommandEvent) error {
	var target *string
	if user, ok := event.SlashCommandInteractionData().OptUser("with"); ok {
		id := user.ID.String()
		target = &id
	}
	if err := cmd.deps.Trades.SetIntent(event.Ctx, event.User().ID.String(), target, nil); err != nil {
		return err
	}
	return event.LaunchActivity()
}
