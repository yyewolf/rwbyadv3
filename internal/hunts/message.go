package hunts

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"

	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The steps of a hunt that are announced.
const (
	noticeVote = "vote"
	noticeHunt = "hunt"
	noticeGoal = "goal"
	noticeEnd  = "end"
)

// VoteRoute is the custom id of the vote menu, with the hunt's id after it.
const VoteRoute = "/event/vote/"

// VoteMenu lets a player pick the teams they want, or nil once the vote is
// closed.
func VoteMenu(h *models.Hunt) []discord.LayoutComponent {
	if h.Status != models.HuntVoting {
		return nil
	}
	options := make([]discord.StringSelectMenuOption, len(h.Teams.V))
	for i, team := range h.Teams.V {
		options[i] = discord.NewStringSelectMenuOption(team, team)
	}
	return []discord.LayoutComponent{discord.NewActionRow(
		discord.NewStringSelectMenu(VoteRoute+h.ID.String(), fmt.Sprintf("Pick up to %s", teams(len(h.Goals.V))), options...).
			WithMinValues(1).
			WithMaxValues(len(h.Goals.V)),
	)}
}

func teams(n int) string { return plural(n, "team") }

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func when(t time.Time) string { return fmt.Sprintf("<t:%d:R>", t.Unix()) }

// bar draws n of total in ten blocks.
func bar(n, total int) string {
	full := min(n*10/max(total, 1), 10)
	return strings.Repeat("🟥", full) + strings.Repeat("⬛", 10-full)
}

// goalLines lists what each goal releases, the reached ones ticked.
func goalLines(h *models.Hunt) string {
	var b strings.Builder
	for i, team := range h.Ranking.V {
		mark := "🔒"
		if i < h.Reached {
			mark = "✅"
		}
		fmt.Fprintf(&b, "%s **%s** at %s\n", mark, team, plural(h.Goals.V[i], "win"))
	}
	return b.String()
}

// Describe is the hunt as /event shows it.
func Describe(s *State) string {
	h := s.Hunt
	switch h.Status {
	case models.HuntVoting:
		var b strings.Builder
		fmt.Fprintf(&b, "Vote for the teams that join the boxes next. The top %d go to the hunt. The vote ends %s.\n\n", len(h.Goals.V), when(h.VoteEndsAt))
		for _, team := range rank(h.Teams.V, s.Votes) {
			fmt.Fprintf(&b, "**%s**: %s\n", team, plural(s.Votes[team], "vote"))
		}
		return b.String()
	case models.HuntRunning:
		goal := h.Goals.V[min(h.Reached, len(h.Goals.V)-1)]
		return fmt.Sprintf("Win arenas in any server to release the teams. The hunt ends %s.\n\n%s **%d/%d**\n\n%s",
			when(h.EndsAt), bar(s.Wins, goal), s.Wins, goal, goalLines(h))
	default:
		return fmt.Sprintf("The hunt is over: %s won.\n\n%s", plural(s.Wins, "arena"), goalLines(h))
	}
}

// command mentions a slash command, by its plain name without a mention.
func command(mention func(string) string, name string) string {
	if mention != nil {
		if m := mention(name); m != "" {
			return m
		}
	}
	return "`/" + name + "`"
}

// boxNotice is the DM telling a fighter that the box of a team arrived.
func boxNotice(h *models.Hunt, goal, color int, mention func(string) string) discord.MessageCreate {
	team := h.Ranking.V[goal]
	return discord.NewMessageCreate().AddEmbeds(discord.NewEmbed().
		WithTitle("🎁 You got a box of "+team).
		WithDescriptionf("You helped release **%s** in %s. Open your box with %s.", team, h.Name, command(mention, "open")).
		WithColor(color))
}

// Notice is the announcement of one step. It reports false when the hunt is
// not there yet.
func Notice(s *State, notice string, goal, color int, mention func(string) string) (discord.MessageCreate, bool) {
	h := s.Hunt
	cmd := func(name string) string { return command(mention, name) }

	var title, text string
	switch notice {
	case noticeVote:
		if h.Status == models.HuntScheduled {
			return discord.MessageCreate{}, false
		}
		title = "🗳️ " + h.Name + ": which teams come next?"
		text = fmt.Sprintf("%s are waiting to join the boxes. Vote for up to %d below: the top %d go to the hunt, where every server fights to release them.\n\nThe vote ends %s. New here? Start with %s.",
			teams(len(h.Teams.V)), len(h.Goals.V), len(h.Goals.V), when(h.VoteEndsAt), cmd("begin"))
	case noticeHunt:
		if len(h.Ranking.V) == 0 {
			return discord.MessageCreate{}, false
		}
		title = "🐺 " + h.Name + ": the hunt is on"
		text = fmt.Sprintf("The vote is in. Win arenas, in any server, to release the teams:\n\n%s\nBosses appear more often until the end, %s. Everyone who helps win an arena gets a box of each team released after it. Follow the count with %s.",
			goalLines(h), when(h.EndsAt), cmd("event"))
	case noticeGoal:
		if goal >= h.Reached {
			return discord.MessageCreate{}, false
		}
		team := h.Ranking.V[goal]
		title = "🎉 " + team + " is out!"
		text = fmt.Sprintf("%s won: %s is in the boxes now. Everyone who fought gets a box of the team in a few minutes, see %s.\n\n",
			plural(h.Goals.V[goal], "arena"), team, cmd("open"))
		if goal+1 < len(h.Ranking.V) {
			text += fmt.Sprintf("Next: **%s** at %s.", h.Ranking.V[goal+1], plural(h.Goals.V[goal+1], "win"))
		} else {
			text += "That was the last goal. Thank you all for hunting!"
		}
	case noticeEnd:
		if h.Status != models.HuntFinished {
			return discord.MessageCreate{}, false
		}
		title = "🏁 " + h.Name + " is over"
		text = fmt.Sprintf("%s won together.\n\n%s\nThe teams still locked wait for another hunt.", plural(s.Wins, "arena"), goalLines(h))
	default:
		return discord.MessageCreate{}, false
	}

	msg := discord.NewMessageCreate().
		AddEmbeds(discord.NewEmbed().WithTitle(title).WithDescription(text).WithColor(color)).
		WithAllowedMentions(&discord.AllowedMentions{})
	if notice == noticeVote {
		msg = msg.AddComponents(VoteMenu(h)...)
	}
	return embedv2.Apply(msg), true
}

// Share is a team's votes in percent of the voters.
func (s *State) Share(team string) int {
	if s.Voters == 0 || !slices.Contains(s.Hunt.Teams.V, team) {
		return 0
	}
	return s.Votes[team] * 100 / s.Voters
}
