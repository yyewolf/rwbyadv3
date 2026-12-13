package duels

import (
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"uuid"

	eng "github.com/yyewolf/rwbyadv3/internal/duels"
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

// Choose handles the fight's Choose move button: the pressing fighter gets
// an ephemeral message with one button per legal choice.
func (cmd *duelsCommand) Choose(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferUpdateMessage()

	id, err := parseDuelID(event)
	if err != nil {
		return err
	}

	d, side, choices, err := cmd.engine().SideChoices(event.Ctx, id, event.User().ID.String())
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		WithContent("Pick your move for turn " + strconv.Itoa(len(d.Choices.V)+1) + ".").
		WithComponents(eng.ChoiceRow(d, side, choices)...).
		WithEphemeral(true),
	)
	return err
}

// Pick handles a choice button in the ephemeral picker.
func (cmd *duelsCommand) Pick(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferCreateMessage(true)

	id, err := parseDuelID(event)
	if err != nil {
		return err
	}
	choice := event.Vars["choice"]

	out, err := cmd.engine().Pick(event.Ctx, id, event.User().ID.String(), choice)
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}

	if out.Resolved {
		return followup(event, "Both moves are in!")
	}
	return followup(event, "Locked in: **"+out.ChoiceLabel+"**. Waiting for your opponent.")
}
