package help

import (
	"fmt"
	"log/slog"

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
	config *env.Config
	app    interfaces.App
	menus  *builder.MenuStore

	embeds map[string]*discord.Embed
}

func HelpCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd helpCommand

	cmd.app = app
	cmd.menus = menus
	cmd.config = app.Config()

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(app, cmd.HandleCommand))
			h.SelectMenuComponent("/"+componentId, builder.WithContextD(app, cmd.HandleInteraction))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *helpCommand) GetSelect(selectedMenu string) []discord.LayoutComponent {
	var options []discord.StringSelectMenuOption

	for _, menu := range cmd.menus.Menus {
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

func (cmd *helpCommand) HandleCommand(logger *slog.Logger, event *handler.CommandEvent) error {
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

func (cmd *helpCommand) HandleInteraction(logger *slog.Logger, data discord.SelectMenuInteractionData, event *handler.ComponentEvent) error {
	if cmd.embeds == nil {
		cmd.generateEmbed()
	}

	menuName := data.(discord.StringSelectMenuInteractionData).Values[0]

	err := event.DeferUpdateMessage()
	if err != nil {
		logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	// Update the embed of the original message
	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(cmd.getEmbed(menuName)).
			AddComponents(cmd.GetSelect(menuName)...),
	)
	if err != nil {
		logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	return nil
}
