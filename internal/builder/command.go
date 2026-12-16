package builder

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

type Menu struct {
	Name  string
	Emoji discord.Emoji
}

type Command struct {
	Create   discord.SlashCommandCreate
	Menu     string
	Handler  handler.CommandHandler // slash handler; nil when only Register routes
	Register func(r handler.Router) // optional extras: components, modals, sub-handlers
}

type SubCommandOptionWithPrefix struct {
	Prefix string
	*discord.ApplicationCommandOptionSubCommand
}

func getSubCommandsRecursive(prefix string, opt discord.ApplicationCommandOption, out *[]SubCommandOptionWithPrefix) {
	switch o := opt.(type) {
	case *discord.ApplicationCommandOptionSubCommandGroup:
		for _, nopt := range o.Options {
			getSubCommandsRecursive(fmt.Sprintf("%s %s", prefix, o.Name), &nopt, out)
		}
	case discord.ApplicationCommandOptionSubCommand:
		getSubCommandsRecursive(prefix, &o, out)
	case *discord.ApplicationCommandOptionSubCommand:
		*out = append(*out, SubCommandOptionWithPrefix{
			Prefix:                             prefix,
			ApplicationCommandOptionSubCommand: o,
		})
	}
}

func (cmd *Command) GetSubCommands() (out []SubCommandOptionWithPrefix) {
	for _, opt := range cmd.Create.Options {
		getSubCommandsRecursive(cmd.Create.Name, opt, &out)
	}

	return out
}
