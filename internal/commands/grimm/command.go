// Package grimm is the /grimm command: fight a random Grimm with your
// selected card, flee, and re-post an active fight.
package grimm

import (
	"errors"
	"math/rand"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	pve "github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

const (
	commandName        = "grimm"
	commandDescription = "Fight a Grimm with your selected card!"

	componentIdChoose    = "/grimm/{fight_id}/choose"
	componentIdPick      = "/grimm/{fight_id}/pick/{turn}/{choice}"
	componentIdArenaJoin = "/grimm/arena/join/{arena_id}"
)

type grimmCommand struct {
	deps *deps.Deps
}

// Commands returns the grimm command and wires the shared engine's message
// renderer, so the timeout workers update the same messages.
func Commands(deps *deps.Deps) []builder.Command {
	if e := pve.Current(); e != nil {
		e.SetRenderer(pve.NewRenderer(e))
	}
	return []builder.Command{
		GrimmCommand(deps),
	}
}

// GrimmCommand builds the /grimm command.
func GrimmCommand(deps *deps.Deps) builder.Command {
	var cmd grimmCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Grimm",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "fight",
					Description: "Send your selected card against a random Grimm",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "flee",
					Description: "Flee your active fight",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Re-post your active fight",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/grimm/fight", cmd.Fight)
			r.Command("/grimm/flee", cmd.Flee)
			r.Command("/grimm/status", cmd.Status)

			r.ButtonComponent(componentIdChoose, cmd.Choose)
			r.ButtonComponent(componentIdPick, cmd.Pick)
			r.ButtonComponent(componentIdArenaJoin, cmd.ArenaJoin)
		},
	}
}

// engine is the shared PvE engine, nil when the app did not build one.
func (cmd *grimmCommand) engine() *pve.Engine { return pve.Current() }

// ephemeral is a short ephemeral message.
func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}

// friendly maps engine errors to short user-facing messages, empty when the
// error should bubble to the generic handler.
func friendly(err error) string {
	switch {
	case errors.Is(err, pve.ErrWrongPlayer):
		return "This fight is not yours."
	case errors.Is(err, pve.ErrNotOpen):
		return "A Grimm fight is already in progress."
	case errors.Is(err, pve.ErrNoSelectedCard):
		return "Select a card with /select first."
	case errors.Is(err, pve.ErrCardUnavailable):
		return "Your selected card is on a mission, listed or gone."
	case errors.Is(err, models.ErrNoPlayer):
		return "You cannot use this yet."
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "that turn already happened"):
		return "That turn already happened."
	case strings.Contains(msg, "that move is no longer available"):
		return "That move is no longer available."
	case strings.Contains(msg, "the fight is over"):
		return "This fight is over."
	case strings.Contains(msg, "no longer exists"):
		return "This fight is no longer available."
	}
	return ""
}

// randomGrimm is a grimm card's id, picked uniformly.
func randomGrimm() (string, bool) {
	var ids []string
	for id, def := range cards.Cards {
		if def.Type == cards.CardTypeGrimm {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", false
	}
	return ids[stats.RandN(0, len(ids))], true
}

// Fight handles /grimm fight: it starts a solo fight against a random Grimm
// and posts the public fight message with a Choose move button.
func (cmd *grimmCommand) Fight(event *handler.CommandEvent) error {
	user := event.User().ID.String()

	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ephemeral("The fights are not ready yet."))
	}

	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		if err == models.ErrNoPlayer {
			return event.CreateMessage(ephemeral("You cannot use this yet."))
		}
		return err
	}
	if player.SelectedCard == nil {
		return event.CreateMessage(ephemeral("Select a card with /select first."))
	}

	grimmID, ok := randomGrimm()
	if !ok {
		return event.CreateMessage(ephemeral("No Grimm roam the world yet."))
	}

	// The Grimm fights near the card's level.
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	level := pve.GrimmLevel(player.SelectedCard.Level, rng)

	f, err := e.Start(event.Ctx, user, models.PveKindSolo, nil, grimmID, level)
	if err != nil {
		if msg := friendly(err); msg != "" {
			return event.CreateMessage(ephemeral(msg))
		}
		return err
	}

	if err := event.CreateMessage(discord.NewMessageCreate().
		AddEmbeds(postEmbed(e, f)).
		AddComponents(pve.ChooseRow(f)),
	); err != nil {
		return err
	}

	msg, err := event.GetInteractionResponse()
	if err != nil {
		return err
	}

	return e.SetMessage(event.Ctx, f.ID, msg.ChannelID.String(), msg.ID.String())
}

// postEmbed is a fight's current embed: the fight while it runs, the outcome
// when it ended.
func postEmbed(e *pve.Engine, f *models.PveFight) discord.Embed {
	fight, err := e.Fight(f)
	if err != nil {
		return pve.FightEmbed(f, nil, nil, nil)
	}
	return pve.FightEmbed(f, fight, nil, nil)
}

// Flee handles /grimm flee.
func (cmd *grimmCommand) Flee(event *handler.CommandEvent) error {
	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ephemeral("The fights are not ready yet."))
	}

	open, err := e.OpenFight(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil {
		return event.CreateMessage(ephemeral("You have no active fight."))
	}

	if err := e.Flee(event.Ctx, event.User().ID.String()); err != nil {
		if msg := friendly(err); msg != "" {
			return event.CreateMessage(ephemeral(msg))
		}
		return err
	}

	return event.CreateMessage(ephemeral("You fled the fight."))
}

// Status handles /grimm status: it re-posts the current state of the active
// fight, so it does not stay scrolled away.
func (cmd *grimmCommand) Status(event *handler.CommandEvent) error {
	e := cmd.engine()
	if e == nil {
		return event.CreateMessage(ephemeral("The fights are not ready yet."))
	}

	open, err := e.OpenFight(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil {
		return event.CreateMessage(ephemeral("You have no fight in progress."))
	}

	return event.CreateMessage(discord.NewMessageCreate().
		AddEmbeds(postEmbed(e, open)).
		AddComponents(pve.ChooseRow(open)),
	)
}
