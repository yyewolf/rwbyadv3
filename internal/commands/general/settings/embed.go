package settings

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

func (cmd *settingsCommand) generator(settings *models.PlayerSetting) discord.Embed {
	embed := discord.NewEmbed().
		WithTitle("Your settings").
		WithColor(cmd.deps.Config.App.BotColor)

	lines := make([]string, 0, len(toggles))
	for _, t := range toggles {
		lines = append(lines, fmt.Sprintf("%s : %s", t.label, utils.BoolToString(t.get(settings))))
	}

	return embed.
		WithDescription("Choose which direct messages you receive from the bot.").
		AddField("Notifications :", utils.Joinln(lines...), true).
		WithEmbedFooter(cmd.deps.Footer())
}

func (cmd *settingsCommand) components(settings *models.PlayerSetting) discord.LayoutComponent {
	var buttons []discord.InteractiveComponent
	for _, t := range toggles {
		button := discord.NewSecondaryButton(
			fmt.Sprintf("%s : %s", t.label, utils.BoolToString(t.get(settings))),
			fmt.Sprintf(componentIdFmt, settings.PlayerID, t.key),
		)
		if t.get(settings) {
			button = discord.NewPrimaryButton(
				fmt.Sprintf("%s : %s", t.label, utils.BoolToString(t.get(settings))),
				fmt.Sprintf(componentIdFmt, settings.PlayerID, t.key),
			)
		}
		buttons = append(buttons, button)
	}

	return discord.NewActionRow(buttons...)
}
