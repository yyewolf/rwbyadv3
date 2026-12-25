package general

import (
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
)

// Discord rejects an embed description longer than this.
const maxDescription = 4096

// ensureEmbeds builds the menu embeds once. The map is only published when the
// build succeeded, so a failed fetch is retried on the next /help instead of
// leaving an empty cache behind for the pod's lifetime.
func (cmd *helpCommand) ensureEmbeds() error {
	cmd.mu.Lock()
	defer cmd.mu.Unlock()

	if cmd.embeds != nil {
		return nil
	}

	commands, err := cmd.deps.Client.Rest.GetGlobalCommands(cmd.config.Discord.AppID, false)
	if err != nil {
		return fmt.Errorf("fetch global commands: %w", err)
	}

	cmd.embeds = cmd.buildEmbeds(commands)
	return nil
}

func (cmd *helpCommand) buildEmbeds(registered []discord.ApplicationCommand) map[string]discord.Embed {
	embeds := make(map[string]discord.Embed)

	for _, menu := range cmd.menus() {
		var lines []string

		for _, command := range cmd.commands() {
			if command.Menu != menu.Name {
				continue
			}

			discordCmd := FindCommandByName(registered, command.Create.Name)
			subcommands := command.GetSubCommands()

			// A parent with subcommands is not clickable itself.
			if len(subcommands) == 0 {
				lines = append(lines, fmt.Sprintf("%s - `%s`", mention(discordCmd, command.Create.Name), command.Create.Description))
			}

			for _, sub := range subcommands {
				full := sub.Prefix + " " + sub.Name
				lines = append(lines, fmt.Sprintf("%s - `%s`", mention(discordCmd, full), sub.Description))
			}
		}

		description := strings.Join(lines, "\n")
		if description == "" {
			description = "No commands here yet."
		}
		if len(description) > maxDescription {
			description = description[:strings.LastIndex(description[:maxDescription], "\n")]
		}

		embeds[menu.Name] = discord.Embed{
			Title:       fmt.Sprintf("%s %s commands :", menu.Emoji.Name, menu.Name),
			Description: description,
			Color:       cmd.deps.Config.App.BotColor,
			Footer:      cmd.deps.Footer(),
		}
	}

	return embeds
}

// mention renders a clickable command mention, or plain text when Discord
// does not know the command (registration failed or is still propagating).
func mention(registered discord.ApplicationCommand, fullName string) string {
	if registered == nil {
		return "`/" + fullName + "`"
	}
	return fmt.Sprintf("</%s:%s>", fullName, registered.ID())
}

func (cmd *helpCommand) getEmbed(menu string) discord.Embed {
	cmd.mu.Lock()
	defer cmd.mu.Unlock()

	if e, ok := cmd.embeds[menu]; ok {
		return e
	}
	return discord.Embed{
		Title:       "Help",
		Description: "This menu does not exist anymore, pick another one below.",
		Color:       cmd.deps.Config.App.BotColor,
	}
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
