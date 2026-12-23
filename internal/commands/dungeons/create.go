package dungeons

import (
	"errors"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "dungeons"
	commandDescription = "Enter a dungeon with your selected card (resumes your run if one is going)"
)

type beginCommand struct {
	deps *deps.Deps
}

func Command(deps *deps.Deps) builder.Command {
	var cmd beginCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Dungeons",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// Commands returns the dungeons commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		Command(deps),
	}
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	resetAfter := dungeons.ResetWindow(cmd.deps.Config.Mode)

	guildID := ""
	if id := event.GuildID(); id != nil {
		guildID = id.String()
	}

	run, _, err := dungeons.EnterRun(event.Ctx, cmd.deps.DB, event.User().ID.String(), guildID, event.Channel().ID().String(), resetAfter)
	if err != nil {
		switch {
		case errors.Is(err, dungeons.ErrNoCard):
			return event.Respond(
				discord.InteractionResponseTypeCreateMessage,
				discord.NewMessageCreate().
					WithEphemeral(true).
					WithContentf("Pick a card with /select first!"),
			)
		case errors.Is(err, dungeons.ErrNoUses):
			return event.Respond(
				discord.InteractionResponseTypeCreateMessage,
				discord.NewMessageCreate().
					WithEphemeral(true).
					WithContentf("You have no more dungeons left!"),
			)
		}
		return err
	}

	// The launch opens this run, ahead of the player's duel or the guild's
	// arena.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchDungeon, GameID: &run.ID})
}
