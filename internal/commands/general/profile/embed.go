package profile

import (
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

func (cmd *profileCommand) generator(currentPlayer *models.Player, held []badges.Earned, discordUser discord.User) discord.Embed {
	embed := discord.NewEmbed()

	embed = embed.WithTitlef("These is your profile %s.", discordUser.EffectiveName())
	embed = embed.WithColor(cmd.deps.Config.App.BotColor)

	embed = embed.AddField(
		"Player :",
		utils.Joinln(
			fmt.Sprintf("Level : **%d**", currentPlayer.Level),
			fmt.Sprintf("XP : **%d**/**%d**", currentPlayer.ExperiencePoints, currentPlayer.ExperiencePointsThreshold),
			fmt.Sprintf("Slots : **%d**", currentPlayer.BackpackLevel),
			fmt.Sprintf("Boxes : **%d**/**%d**", len(currentPlayer.Lootboxes), currentPlayer.BackpackLevel),
			fmt.Sprintf("Liens : **%d** (**%d** locked)", currentPlayer.Liens, currentPlayer.LiensInAuction),
			fmt.Sprintf("Gold stars : **%d**", currentPlayer.GoldStars),
		),
		true,
	)

	embed = embed.AddField(
		"Badges :",
		badgeLine(held),
		true,
	)

	counts := currentPlayer.LootBoxesCount()

	embed = embed.AddField(
		"Inventory :",
		utils.Joinln(
			fmt.Sprintf("Cards : **%d**/**%d** (**%d** reserved)", len(currentPlayer.Cards), currentPlayer.MaxSlots(cmd.deps.Config.App.BackpackSize), currentPlayer.BackpackReservedSlots),
			fmt.Sprintf("Classic boxes : **%d**", counts[models.LootBoxClassic]),
			fmt.Sprintf("Rare boxes : **%d**", counts[models.LootBoxRare]),
			fmt.Sprintf("Special boxes : **%d**", counts[models.LootBoxSpecial]),
		),
		true,
	)

	// Activities
	dungeonActivity := currentPlayer.GetDungeonState()

	embed = embed.AddField(
		"Activities :",
		utils.Joinln(
			dungeonActivity.RenderUser(),
		),
		true,
	)

	embed = embed.WithEmbedFooter(cmd.deps.Footer())

	return embed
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
