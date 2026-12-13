package grimm

import (
	"errors"
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/models"
	pve "github.com/yyewolf/rwbyadv3/internal/pve"
)

// followup replies ephemerally to an already-acknowledged interaction.
func followup(event *handler.ComponentEvent, content string) error {
	_, err := event.CreateFollowupMessage(ephemeral(content))
	return err
}

// parseFightID reads the fight id from the component route.
func parseFightID(event *handler.ComponentEvent) (uuid.UUID, error) {
	return uuid.Parse(event.Vars["fight_id"])
}

// Choose handles the fight's Choose move button: the player gets an
// ephemeral message with one button per legal choice.
func (cmd *grimmCommand) Choose(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferUpdateMessage()

	e := cmd.engine()
	if e == nil {
		return followup(event, "The fights are not ready yet.")
	}

	id, err := parseFightID(event)
	if err != nil {
		return err
	}

	f, choices, err := e.SideChoices(event.Ctx, id, event.User().ID.String())
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		WithContent("Pick your move for turn " + strconv.Itoa(len(f.Choices.V)+1) + ". The Grimm answers at once.").
		WithComponents(pve.PickRow(f, len(f.Choices.V)+1, choices)...).
		WithEphemeral(true),
	)
	return err
}

// Pick handles a choice button in the ephemeral picker: the turn resolves at
// once, the Grimm answering in the same moment.
func (cmd *grimmCommand) Pick(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferCreateMessage(true)

	e := cmd.engine()
	if e == nil {
		return followup(event, "The fights are not ready yet.")
	}

	id, err := parseFightID(event)
	if err != nil {
		return err
	}
	turn, err := strconv.Atoi(event.Vars["turn"])
	if err != nil {
		return err
	}
	choice := event.Vars["choice"]

	out, err := e.Pick(event.Ctx, id, event.User().ID.String(), choice, turn)
	if err != nil {
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}

	if out.Finished {
		return followup(event, "The fight is over.")
	}
	return followup(event, "The Grimm answered!")
}

// ArenaJoin handles the arena message's Join button: it starts the player's
// personal fight against the boss, which they play like a solo fight while
// their turns feed the shared pool.
func (cmd *grimmCommand) ArenaJoin(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	event.DeferCreateMessage(true)

	e := cmd.engine()
	if e == nil {
		return followup(event, "The fights are not ready yet.")
	}

	arenaID, err := uuid.Parse(event.Vars["arena_id"])
	if err != nil {
		return err
	}

	f, err := arenas.Join(event.Ctx, cmd.deps, arenaID, event.User().ID.String())
	if err != nil {
		switch {
		case errors.Is(err, arenas.ErrArenaOver):
			return followup(event, "The arena is over.")
		case errors.Is(err, arenas.ErrAlreadyJoined):
			return followup(event, "You already joined this arena.")
		case errors.Is(err, models.ErrNoPlayer):
			return followup(event, "You cannot use this yet.")
		}
		if msg := friendly(err); msg != "" {
			return followup(event, msg)
		}
		return err
	}

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		AddEmbeds(postEmbed(e, f)).
		AddComponents(pve.ChooseRow(f)).
		WithEphemeral(true),
	)
	return err
}
