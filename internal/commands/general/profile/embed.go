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

// embed carries what the banner cannot draw: badges are emojis, and the
// timers are Discord timestamps that tick in the reader's timezone.
func (cmd *profileCommand) embed(user discord.User, p *models.Player, held []badges.Earned) discord.Embed {
	embed := ui.Embed(cmd.deps, user.EffectiveName()+"'s profile")
	if p.SelectedCard != nil {
		embed = embed.WithColor(p.SelectedCard.RarityToColor())
	}

	status := []string{p.GetDungeonState().RenderUser()}
	if p.XPBoostActive(time.Now()) {
		status = append(status, fmt.Sprintf("⚡ - `XP boost` (until <t:%d:t>)", p.XPBoostUntil.Unix()))
	}

	return embed.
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

// badgeLine renders the profile's Badges field: the held badges' emojis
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
