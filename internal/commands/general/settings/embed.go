package settings

import (
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
	shared "github.com/yyewolf/rwbyadv3/internal/settings"
)

func (cmd *settingsCommand) generator(settings *models.PlayerSetting) discord.Embed {
	embed := discord.NewEmbed().
		WithTitle("Your settings").
		WithColor(cmd.deps.Config.App.BotColor)

	lines := make([]string, 0, len(shared.PlayerToggles))
	for _, t := range shared.PlayerToggles {
		lines = append(lines, fmt.Sprintf("%s : %s", t.Label, checkmark(t.Get(settings))))
	}

	return embed.
		WithDescription("Choose which direct messages you receive from the bot.").
		AddField("Notifications :", strings.Join(lines, "\n"), true).
		WithEmbedFooter(cmd.deps.Footer())
}

func (cmd *settingsCommand) components(settings *models.PlayerSetting) discord.LayoutComponent {
	var buttons []discord.ActionRowSubComponent
	for _, t := range shared.PlayerToggles {
		button := discord.NewSecondaryButton(
			fmt.Sprintf("%s : %s", t.Label, checkmark(t.Get(settings))),
			fmt.Sprintf(componentIdFmt, settings.PlayerID, t.Key),
		)
		if t.Get(settings) {
			button = discord.NewPrimaryButton(
				fmt.Sprintf("%s : %s", t.Label, checkmark(t.Get(settings))),
				fmt.Sprintf(componentIdFmt, settings.PlayerID, t.Key),
			)
		}
		buttons = append(buttons, button)
	}

	return discord.NewActionRow(buttons...)
}

// checkmark shows a setting's state as an emoji.
func checkmark(on bool) string {
	if on {
		return "✔️"
	}
	return "❌"
}
