package general

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/badges"
)

func (cmd *badgesCommand) generator(held []badges.Earned, user discord.User) discord.Embed {
	embed := discord.NewEmbed().
		WithTitlef("%s's badges (%s)", user.EffectiveName(), badgeCount(held)).
		WithColor(cmd.deps.Config.App.BotColor)

	if fields := badgeFields(held); len(fields) > 0 {
		embed = embed.AddFields(fields...)
	} else {
		embed = embed.AddField("Badges :", badgeNone(), true)
	}

	return embed.WithEmbedFooter(cmd.deps.Footer())
}

// badgeFields is one field per held badge, in registry order: "emoji
// **Name**" over the badge's description and the instant it was earned.
func badgeFields(held []badges.Earned) []discord.EmbedField {
	if len(held) == 0 {
		return nil
	}

	inline := true
	fields := make([]discord.EmbedField, 0, len(held))
	for _, earned := range held {
		fields = append(fields, discord.EmbedField{
			Name:   fmt.Sprintf("%s **%s**", earned.Emoji, earned.Name),
			Value:  fmt.Sprintf("%s\nEarned <t:%d:d>", earned.Description, earned.EarnedAt.Unix()),
			Inline: &inline,
		})
	}

	return fields
}

// badgeCount is the earned / registry-total count for the title: earned
// badges only, since granted badges cannot be worked towards.
func badgeCount(held []badges.Earned) string {
	earned, total := badges.CountEarnedKind(held)
	return fmt.Sprintf("%d / %d", earned, total)
}

// badgeNone is the placeholder when a player holds no badge.
func badgeNone() string {
	return "None yet"
}
