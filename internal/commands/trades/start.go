package trades

import (
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Start launches the Activity on the target's offer form when a player is
// given, on the inbox otherwise.
func (cmd *tradesCommand) Start(event *handler.CommandEvent) error {
	var target *string
	if user, ok := event.SlashCommandInteractionData().OptUser("with"); ok {
		id := user.ID.String()
		target = &id
	}
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchTrade, TargetID: target})
}
