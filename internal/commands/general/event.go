package general

import (
	"errors"
	"strings"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
)

const (
	eventName        = "event"
	eventDescription = "See the community hunt: vote for the next teams and follow the goals"
)

type eventCommand struct {
	deps *deps.Deps
}

// EventCommand builds the /event command and routes the vote menus, its own and
// those of the announcements.
func EventCommand(deps *deps.Deps) builder.Command {
	cmd := eventCommand{deps: deps}

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        eventName,
			Description: eventDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.SelectMenuComponent(hunts.VoteRoute+"{hunt}", cmd.Vote)
		},
	}
}

func (cmd *eventCommand) HandleCommand(event *handler.CommandEvent) error {
	state, err := hunts.Current(event.Ctx, cmd.deps.DB)
	if err != nil {
		return err
	}
	if state == nil {
		return event.CreateMessage(ui.Ephemeral("No community hunt is running right now."))
	}
	embed := ui.Embed(cmd.deps, state.Hunt.Name).WithDescription(hunts.Describe(state))
	return ui.Reply(event, embed, hunts.VoteMenu(state.Hunt)...)
}

// Vote records the teams picked in a vote menu.
func (cmd *eventCommand) Vote(data discord.SelectMenuInteractionData, event *handler.ComponentEvent) error {
	id, err := uuid.Parse(event.Vars["hunt"])
	if err != nil {
		return err
	}
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	picks := data.(discord.StringSelectMenuInteractionData).Values
	service := hunts.Service{DB: cmd.deps.DB}
	err = service.Vote(event.Ctx, id, player.ID, picks)
	var refused hunts.Refused
	if errors.As(err, &refused) {
		return event.CreateMessage(ui.Ephemeral(refused.Error()))
	}
	if err != nil {
		return err
	}
	return event.CreateMessage(ui.Ephemeral("You voted for " + strings.Join(picks, ", ") + ". Pick again to change your vote."))
}
