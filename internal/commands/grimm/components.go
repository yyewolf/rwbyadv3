package grimm

import (
	"time"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/activities"

	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ArenaJoin handles the arena message's Join button: it launches the
// Activity, where the player fights the arena in real time. No defer comes
// first: the launch itself is the interaction's response. An arena that
// already ended answers with a short ephemeral note instead.
func (cmd *grimmCommand) ArenaJoin(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	arenaID, err := uuid.Parse(event.Vars["arena_id"])
	if err != nil {
		return err
	}

	a, err := cmd.deps.DB.Arenas.Find(event.Ctx, arenaID)
	if err != nil {
		return err
	}
	if a.Status != models.ArenaActive || time.Now().After(a.EndsAt) {
		return event.CreateMessage(ui.Ephemeral("The arena is over."))
	}
	// The launch opens this arena, ahead of the player's duel or dungeon
	// run.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ComponentInteraction,
		models.ActivityLaunch{Kind: models.LaunchArena, GameID: &a.ID})
}
