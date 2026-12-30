package rewards

import (
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stars"
)

const (
	starsName        = "star"
	starsDescription = "Get a Rare box for starring the GitHub repository"
)

// alreadyPaid answers a player whose star was already rewarded.
const alreadyPaid = "You already got your Rare box for starring the repository. Thank you!"

type starCommand struct {
	deps *deps.Deps
}

func StarCommand(deps *deps.Deps) builder.Command {
	var cmd starCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Rewards",
		Create: discord.SlashCommandCreate{
			Name:        starsName,
			Description: starsDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *starCommand) HandleCommand(event *handler.CommandEvent) error {
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithGithubStars)
	if err != nil {
		return err
	}

	star := player.GithubStar
	if star != nil && star.RewardedAt != nil {
		return event.CreateMessage(ui.Ephemeral(alreadyPaid))
	}

	// A star verified before the reward existed is paid without asking
	// GitHub again: the account it was verified with is on the row.
	if githubUserID, ok := stars.Pending(star); ok {
		err := stars.Claim(event.Ctx, cmd.deps.DB, player.ID, githubUserID, time.Now())
		switch {
		case err == nil:
			return event.CreateMessage(ui.Ephemeral(stars.PaidMessage(cmd.deps.CommandMention("open"))))
		case errors.Is(err, stars.ErrAlreadyClaimed):
			return event.CreateMessage(ui.Ephemeral(alreadyPaid))
		default:
			return err
		}
	}

	state := &models.AuthState{
		PlayerID:  &player.ID,
		ExpiresAt: time.Now().Add(stars.LinkLifetime),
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
		WithContent("Star the repository on GitHub, then verify your star to get a **Rare box**. The verify link works for an hour.").
		AddActionRow(
			discord.NewLinkButton("Star the repository", repo),
			discord.NewLinkButton("Verify my star", url+"?s="+state.ID.String()),
		).
		WithEphemeral(true))
}
