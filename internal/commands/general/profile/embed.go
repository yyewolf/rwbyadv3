package profile

import (
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// badgeNames are the held badges' names, for the banner's badge chips:
// its fonts cannot draw the emojis.
func badgeNames(held []badges.Earned) []string {
	names := make([]string, 0, len(held))
	for _, badge := range held {
		names = append(names, badge.Name)
	}
	return names
}

// statusLines are the timers running at now, for the banner: when the
// dungeons come back and how long an XP boost has left.
func statusLines(p *models.Player, dungeons *models.PlayerDungeonState, now time.Time) []string {
	var lines []string
	if dungeons.Reset.After(now) {
		lines = append(lines, "Dungeons back in "+shortDuration(dungeons.Reset.Sub(now)))
	}
	if p.XPBoostActive(now) {
		lines = append(lines, "XP boost "+shortDuration(p.XPBoostUntil.Sub(now))+" left")
	}
	return lines
}

// shortDuration writes d to the minute, rounded up: "3h 20m", "45m", "2d 4h".
func shortDuration(d time.Duration) string {
	m := int((d + time.Minute - 1) / time.Minute)
	switch days, hours, mins := m/(24*60), m/60%24, m%60; {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", max(mins, 1))
	}
}

// fallbackEmbed is the profile as text, sent only when the banner cannot
// be drawn.
func (cmd *profileCommand) fallbackEmbed(user discord.User, p *models.Player, held []badges.Earned, n numbers) discord.Embed {
	embed := ui.Embed(cmd.deps, user.EffectiveName()+"'s profile")
	if p.SelectedCard != nil {
		embed = embed.WithColor(p.SelectedCard.RarityToColor())
	}

	status := []string{p.GetDungeonState().RenderUser()}
	if p.XPBoostActive(time.Now()) {
		status = append(status, fmt.Sprintf("⚡ - `XP boost` (until <t:%d:t>)", p.XPBoostUntil.Unix()))
	}

	return embed.
		AddField("Player :", cmd.numbersText(p, n), false).
		AddField("Badges :", badgeLine(held), true).
		AddField("Activities :", utils.Joinln(status...), true)
}

// numbersText is the banner's numbers as text, for when it cannot be drawn.
func (cmd *profileCommand) numbersText(p *models.Player, n numbers) string {
	return utils.Joinln(
		fmt.Sprintf("Level : **%d** (%d/%d XP)", p.Level, p.ExperiencePoints, p.ExperiencePointsThreshold),
		fmt.Sprintf("Liens : **%d**Ⱡ (**%d** in auctions)", p.Liens, p.LiensInAuction),
		fmt.Sprintf("Gold stars : **%d**", p.GoldStars),
		fmt.Sprintf("Cards : **%d**/**%d**", n.cards, p.MaxSlots(cmd.deps.Config.App.BackpackSize)),
		fmt.Sprintf("Boxes : **%d**/**%d**", n.boxes, p.BackpackLevel),
	)
}

// badgeLine renders the fallback's Badges field: the held badges' emojis
// joined by spaces, or "None yet" when the player holds none.
func badgeLine(held []badges.Earned) string {
	if len(held) == 0 {
		return "None yet"
	}

	emojis := make([]string, 0, len(held))
	for _, badge := range held {
		emojis = append(emojis, badge.Emoji)
	}

	return strings.Join(emojis, " ")
}
