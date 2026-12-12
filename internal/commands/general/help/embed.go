package help

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
)

func (cmd *helpCommand) generateEmbed() {
	commands, _ := cmd.deps.Client.Rest.GetGlobalCommands(cmd.config.Discord.AppID, false)

	cmd.embeds = make(map[string]*discord.Embed)
	menus := cmd.menus()

	for _, menu := range menus {
		embed := &discord.Embed{
			Title:  fmt.Sprintf("%s %s commands :", menu.Emoji.Name, menu.Name),
			Color:  cmd.deps.Config.App.BotColor,
			Footer: cmd.deps.Footer(),
		}

		for _, command := range cmd.commands() {
			if command.Menu != menu.Name {
				continue
			}

			discordCmd := FindCommandByName(commands, command.Create.Name)

			subcommands := command.GetSubCommands()

			// This is not clickable if there are subcommands below
			if len(subcommands) == 0 {
				embed.Description += fmt.Sprintf("</%s:%s> - `%s`\n", discordCmd.Name(), discordCmd.ID(), command.Create.Description)
			}

			for _, subcommand := range subcommands {
				embed.Description += fmt.Sprintf("</%s %s:%s> - `%s`\n", subcommand.Prefix, subcommand.Name, discordCmd.ID(), subcommand.Description)
			}
		}

		cmd.embeds[menu.Name] = embed
	}
}

func (cmd *helpCommand) getEmbed(menu string) discord.Embed {
	e, ok := cmd.embeds[menu]
	if !ok {
		return discord.Embed{}
	}
	return *e
}

// HELPER FUNCTIONS
func FindCommandByName(commands []discord.ApplicationCommand, name string) discord.ApplicationCommand {
	for _, command := range commands {
		if command.Name() == name {
			return command
		}
	}

	return nil
}
