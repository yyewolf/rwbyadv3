package stars

import (
	"net/url"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "star"
	commandDescription = "Get a reward for starring the github repository"
)

type starCommand struct {
	app interfaces.App
}

func StarCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd starCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Group(func(r handler.Router) {
				r.Use(builder.Interaction(app))
				r.Command("/"+commandName, cmd.HandleCommand)
			})
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *starCommand) HandleCommand(event *handler.CommandEvent) error {
	player, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID, models.WithGithubStars)
	if err != nil {
		return err
	}

	if player.GithubStar.HasStarred {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithContentf("You already starred the repo!").
				WithEphemeral(true),
		)
	}

	state := &models.AuthState{
		PlayerID:  &player.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
		Type:      models.GithubCheckStar,
	}

	err = cmd.app.Db().AuthStates.Insert(event.Ctx, state)
	if err != nil {
		return err
	}

	cfg := cmd.app.Config()

	url, err := url.JoinPath(cfg.Github.App.BaseURI, "/")
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithContentf("Please star the [repository](https://github.com/%s/%s).\nYou can then click this link to verify your star: %s?s=%s",
				cfg.Github.Username,
				cfg.Github.Repository,
				url,
				state.ID,
			).
			WithEphemeral(true),
	)
}
