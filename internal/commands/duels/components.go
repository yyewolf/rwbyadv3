package duels

import (
	"log/slog"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/models"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

// followup replies ephemerally to an already-acknowledged interaction.
func followup(event *handler.ComponentEvent, content string) error {
	_, err := event.CreateFollowupMessage(ui.Ephemeral(content))
	return err
}

// parseDuelID reads the duel id from the component route.
func parseDuelID(event *handler.ComponentEvent) (uuid.UUID, error) {
	return uuid.Parse(event.Vars["duel_id"])
}

// Accept handles the challenge's Accept button: only the challenged player
// may press it. Accepting launches the Activity straight away, so the duel
// does not need a second click on Join duel.
func (cmd *duelsCommand) Accept(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	id, err := parseDuelID(event)
	if err != nil {
		return err
	}

	_, err = cmd.engine().Accept(event.Ctx, id, event.User().ID.String())
	if err != nil {
		if msg := friendly(err); msg != "" {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		return err
	}
	// The launch opens this duel, ahead of the player's dungeon run or the
	// guild's arena.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ComponentInteraction,
		models.ActivityLaunch{Kind: models.LaunchDuel, GameID: &id})
}

// Decline handles the challenge's Decline button.
func (cmd *duelsCommand) Decline(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferUpdateMessage()

	id, err := parseDuelID(event)
	if err != nil {
		return err
	}

	_, err = cmd.engine().Decline(event.Ctx, id, event.User().ID.String())
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}
	return nil
}

// Join handles the fight's Join duel button: it launches the Activity for
// anyone, which decides between fighter and spectator.
func (cmd *duelsCommand) Join(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	id, err := parseDuelID(event)
	if err != nil {
		return err
	}
	// The launch opens this duel, as a fighter or a spectator.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ComponentInteraction,
		models.ActivityLaunch{Kind: models.LaunchDuel, GameID: &id})
}

// legacyNotice answers the move buttons of duel messages posted before duels
// moved to the Activity.
const legacyNotice = "Duels are now played in the Activity. Press **Join duel**."

// Legacy handles the old move buttons: it points the player to the
// Activity and redraws the message with the Join duel layout.
func (cmd *duelsCommand) Legacy(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Reply first: the refresh loads and edits, and could outlast the
	// interaction's 3 s window.
	if err := event.CreateMessage(ui.Ephemeral(legacyNotice)); err != nil {
		return err
	}
	if id, err := parseDuelID(event); err == nil {
		cmd.refresh(event, id)
	}
	return nil
}

// refresh redraws a duel's message from its row, best effort.
func (cmd *duelsCommand) refresh(event *handler.ComponentEvent, id uuid.UUID) {
	e := cmd.engine()
	if e == nil {
		return
	}
	d, err := e.Load(event.Ctx, id)
	if err != nil {
		slog.Warn("legacy duel button: could not load the duel", "err", err, "duel_id", id)
		return
	}
	e.Refresh(event.Ctx, d)
}
