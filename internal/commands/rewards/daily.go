package rewards

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/votes"
)

const (
	dailyName        = "daily"
	dailyDescription = "See what your last Top.GG vote paid"
)

type dailyCommand struct {
	deps *deps.Deps
}

func DailyCommand(deps *deps.Deps) builder.Command {
	var cmd dailyCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Rewards",
		Create: discord.SlashCommandCreate{
			Name:        dailyName,
			Description: dailyDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

// HandleCommand shows what the player's last vote paid. Votes pay when they
// arrive; a vote left waiting from before that is paid here first.
func (cmd *dailyCommand) HandleCommand(event *handler.CommandEvent) error {
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	// TODO(votes): drop with votes.ClaimPending.
	paid, err := votes.ClaimPending(event.Ctx, cmd.deps.DB, cmd.deps.Rand, player.ID)
	switch {
	case err == nil:
		return cmd.show(event, paid, true)
	case !errors.Is(err, votes.ErrNothingPending):
		return err
	}

	daily, err := cmd.deps.DB.GetOrCreateDaily(event.Ctx, player.ID)
	if err != nil {
		return err
	}
	if last, ok := votes.Last(daily); ok {
		return cmd.show(event, last, false)
	}
	return cmd.notVoted(event)
}

// show lists what a vote paid and when the player can vote again. justPaid
// says this /daily paid it, rather than the vote on arrival.
func (cmd *dailyCommand) show(event *handler.CommandEvent, paid votes.Paid, justPaid bool) error {
	lines := []string{"Thank you for your vote! Here's what you got :"}
	if !justPaid {
		lines = []string{fmt.Sprintf("Your last vote, <t:%d:R>, paid :", paid.At.Unix())}
	}
	lines = append(lines, "")
	lines = append(lines, votes.RewardLines(paid.VoteReward)...)
	lines = append(lines, "", nextVote(paid.At, time.Now()))

	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(ui.Embed(cmd.deps, fmt.Sprintf("Daily Reward : (%d 🔥)", paid.Streak)).
			WithDescription(strings.Join(lines, "\n"))).
		AddActionRow(discord.NewLinkButton("Vote", cmd.deps.Config.VoteURL())).
		WithEphemeral(true)))
}

// nextVote tells when the player can vote again and whether the streak
// still holds.
func nextVote(last, now time.Time) string {
	switch {
	case now.Before(last.Add(votes.Cooldown)):
		return fmt.Sprintf("You can vote again <t:%d:R>.", last.Add(votes.Cooldown).Unix())
	case !now.After(last.Add(votes.StreakWindow)):
		return fmt.Sprintf("You can vote again now! Your streak ends <t:%d:R>.", last.Add(votes.StreakWindow).Unix())
	default:
		return "You can vote again now! Your streak ended: your next vote starts a new one."
	}
}

// notVoted tells the player to vote, with a button to the vote page.
func (cmd *dailyCommand) notVoted(event *handler.CommandEvent) error {
	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(ui.Embed(cmd.deps, "Daily Reward :").
			WithDescription("Vote for the bot on Top.GG: each vote pays a reward, more as your streak grows!")).
		AddActionRow(discord.NewLinkButton("Vote", cmd.deps.Config.VoteURL())).
		WithEphemeral(true)))
}
