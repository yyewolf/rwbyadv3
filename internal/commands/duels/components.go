package duels

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"uuid"
)

// followup replies ephemerally to an already-acknowledged interaction.
func followup(event *handler.ComponentEvent, content string) error {
	_, err := event.CreateFollowupMessage(ephemeral(content))
	return err
}

// parseDuelID reads the duel id from the component route.
func parseDuelID(event *handler.ComponentEvent) (uuid.UUID, error) {
	return uuid.Parse(event.Vars["duel_id"])
}

// Accept handles the challenge's Accept button: only the challenged player
// may press it.
func (cmd *duelsCommand) Accept(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferUpdateMessage()

	id, err := parseDuelID(event)
	if err != nil {
		return err
	}

	_, err = cmd.engine().Accept(event.Ctx, id, event.User().ID.String())
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}
	return nil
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
	return event.LaunchActivity()
}
