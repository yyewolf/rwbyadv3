package stars

import (
	"fmt"
	"net/url"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "star"
	commandDescription = "Get a reward for starring the github repository"
)

type starCommand struct {
	deps *deps.Deps
}

func StarCommand(deps *deps.Deps) builder.Command {
	var cmd starCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Rewards",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *starCommand) HandleCommand(event *handler.CommandEvent) error {
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithGithubStars)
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

	err = cmd.deps.DB.AuthStates.Insert(event.Ctx, state)
	if err != nil {
		return err
	}

	cfg := cmd.deps.Config

	url, err := url.JoinPath(cfg.Github.App.BaseURI, "/")
	if err != nil {
		return err
	}

	repo := fmt.Sprintf("https://github.com/%s/%s", cfg.Github.Username, cfg.Github.Repository)

	return event.CreateMessage(discord.NewMessageCreate().
		WithContent("Star the repository, then come back and verify your star to get your reward !").
		AddActionRow(
			discord.NewLinkButton("Star the repository", repo),
			discord.NewLinkButton("Verify my star", url+"?s="+state.ID.String()),
		).
		WithEphemeral(true))
}
