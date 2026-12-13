// Package duels is the /duel command: challenge another player, fight with
// Discord buttons, forfeit, and re-post an active duel.
package duels

import (
	"errors"
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	eng "github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "duel"
	commandDescription = "Duel another player with your selected card!"

	componentIdAccept  = "/duel/{duel_id}/accept"
	componentIdDecline = "/duel/{duel_id}/decline"
	componentIdChoose  = "/duel/{duel_id}/choose"
	componentIdPick    = "/duel/{duel_id}/pick/{choice}"
)

type duelsCommand struct {
	deps *deps.Deps
}

// Commands returns the duels command and wires the shared engine's message
// renderer, so the timeout workers update the same messages.
func Commands(deps *deps.Deps) []builder.Command {
	if e := eng.Current(); e != nil {
		e.SetRenderer(eng.NewRenderer(e))
	}
	return []builder.Command{
		DuelsCommand(deps),
	}
}

// DuelsCommand builds the /duel command.
func DuelsCommand(deps *deps.Deps) builder.Command {
	var cmd duelsCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Duels",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "challenge",
					Description: "Challenge another player",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionUser{
							Name:        "player",
							Description: "Who do you want to duel?",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "forfeit",
					Description: "Forfeit your active duel",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Re-post your active duel",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/duel/challenge", cmd.Challenge)
			r.Command("/duel/forfeit", cmd.Forfeit)
			r.Command("/duel/status", cmd.Status)

			r.ButtonComponent(componentIdAccept, cmd.Accept)
			r.ButtonComponent(componentIdDecline, cmd.Decline)
			r.ButtonComponent(componentIdChoose, cmd.Choose)
			r.ButtonComponent(componentIdPick, cmd.Pick)
		},
	}
}

// engine is the shared duel engine, nil when the app did not build one.
func (cmd *duelsCommand) engine() *eng.Engine { return eng.Current() }

// ephemeral is a short ephemeral message.
func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}

// friendly maps engine errors to short user-facing messages, empty when the
// error should bubble to the generic handler.
func friendly(err error) string {
	switch {
	case errors.Is(err, eng.ErrWrongPlayer):
		return "This duel is not yours."
	case errors.Is(err, eng.ErrNotOpen):
		return "A duel is already in progress."
	case errors.Is(err, models.ErrNoPlayer):
		return "You cannot use this yet."
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "already locked in a move"):
		return "You already locked in a move for this turn."
	case strings.Contains(msg, "that move is no longer available"):
		return "That move is no longer available."
	case strings.Contains(msg, "no longer available"),
		strings.Contains(msg, "not accepted yet"),
		strings.Contains(msg, "the duel is over"),
		strings.Contains(msg, "a card changed under it"):
		return "This duel is no longer available."
	case strings.Contains(msg, "select a card"):
		return "Select a card with /select first."
	}
	return ""
}

// mention is a player mention.
func mention(playerID string) string { return fmt.Sprintf("<@%s>", playerID) }
