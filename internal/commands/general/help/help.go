package help

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

const (
	commandName        = "help"
	commandDescription = "Displays the help menu"

	componentId = "help_menu"
)

type helpCommand struct {
	config   *env.Config
	app      interfaces.App
	commands func() []builder.Command
	menus    func() []builder.Menu

	embeds map[string]*discord.Embed
}

func HelpCommand(app interfaces.App, commands func() []builder.Command, menus func() []builder.Menu) builder.Command {
	var cmd helpCommand

	cmd.app = app
	cmd.commands = commands
	cmd.menus = menus
	cmd.config = app.Config()

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.SelectMenuComponent("/"+componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *helpCommand) GetSelect(selectedMenu string) []discord.LayoutComponent {
	var options []discord.StringSelectMenuOption

	for _, menu := range cmd.menus() {
		opt := discord.NewStringSelectMenuOption(
			fmt.Sprintf("%s %s", menu.Emoji.Name, menu.Name),
			menu.Name,
		)
		opt.Default = menu.Name == selectedMenu
		options = append(options, opt)
	}

	return []discord.LayoutComponent{
		discord.NewActionRow(discord.NewStringSelectMenu(componentId, "", options...)),
	}
}

func (cmd *helpCommand) HandleCommand(event *handler.CommandEvent) error {
	if cmd.embeds == nil {
		cmd.generateEmbed()
	}

	var defaultMenu = "General"

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			AddEmbeds(cmd.getEmbed(defaultMenu)).
			AddComponents(cmd.GetSelect(defaultMenu)...),
	)
}

func (cmd *helpCommand) HandleInteraction(data discord.SelectMenuInteractionData, event *handler.ComponentEvent) error {
	if cmd.embeds == nil {
		cmd.generateEmbed()
	}

	menuName := data.(discord.StringSelectMenuInteractionData).Values[0]

	err := event.DeferUpdateMessage()
	if err != nil {
		event.Client().Logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	// Update the embed of the original message
	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(cmd.getEmbed(menuName)).
			AddComponents(cmd.GetSelect(menuName)...),
	)
	if err != nil {
		event.Client().Logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	return nil
}
