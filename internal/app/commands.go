package app

import (
	"github.com/disgoorg/disgo/discord"
)

func (a *App) loadCommandMentions() error {
	commands, err := a.deps.Client.Rest.GetGlobalCommands(a.deps.Config.Discord.AppID, false)
	if err != nil {
		return err
	}

	mentions := make(map[string]string)

	for _, c := range commands {
		if c.Type() != discord.ApplicationCommandTypeSlash {
			continue
		}

		command := c.(discord.SlashCommand)
		mentions[command.Name()] = command.Mention()

		for _, opt := range command.Options {
			switch opt.Type() {
			case discord.ApplicationCommandOptionTypeSubCommandGroup:
				mentions[command.Name()+" "+opt.OptionName()] = discord.SlashCommandMention(command.ID(), command.Name()+" "+opt.OptionName())

				for _, opt := range command.Options {
					if opt.Type() != discord.ApplicationCommandOptionTypeSubCommand {
						continue
					}
					mentions[command.Name()+" "+opt.OptionName()] = discord.SlashCommandMention(command.ID(), command.Name()+" "+opt.OptionName())
				}
			case discord.ApplicationCommandOptionTypeSubCommand:
				mentions[command.Name()+" "+opt.OptionName()] = discord.SlashCommandMention(command.ID(), command.Name()+" "+opt.OptionName())
			}
		}
	}

	a.deps.SetCommandMentions(mentions)
	return nil
}
