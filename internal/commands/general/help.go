package general

import (
	"fmt"
	"sync"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/env"
)

const (
	helpName        = "help"
	helpDescription = "Displays the help menu"

	helpComponentID = "help_menu"
)

type helpCommand struct {
	config   *env.Config
	deps     *deps.Deps
	commands func() []builder.Command
	menus    func() []builder.Menu

	mu     sync.Mutex
	embeds map[string]discord.Embed
}

func HelpCommand(deps *deps.Deps, commands func() []builder.Command, menus func() []builder.Menu) builder.Command {
	var cmd helpCommand

	cmd.deps = deps
	cmd.commands = commands
	cmd.menus = menus
	cmd.config = deps.Config

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        helpName,
			Description: helpDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.SelectMenuComponent("/"+helpComponentID, cmd.HandleInteraction)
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
		discord.NewActionRow(discord.NewStringSelectMenu("/"+helpComponentID, "", options...)),
	}
}

func (cmd *helpCommand) HandleCommand(event *handler.CommandEvent) error {
	if err := cmd.ensureEmbeds(); err != nil {
		return err
	}

	var defaultMenu = "General"

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		embedv2.Apply(discord.NewMessageCreate().
			AddEmbeds(cmd.getEmbed(defaultMenu)).
			AddComponents(cmd.GetSelect(defaultMenu)...)),
	)
}

func (cmd *helpCommand) HandleInteraction(data discord.SelectMenuInteractionData, event *handler.ComponentEvent) error {
	if err := cmd.ensureEmbeds(); err != nil {
		return err
	}

	menuName := data.(discord.StringSelectMenuInteractionData).Values[0]

	err := event.DeferUpdateMessage()
	if err != nil {
		event.Client().Logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	// Update the embed of the original message
	_, err = event.UpdateInteractionResponse(
		embedv2.ApplyUpdate(discord.NewMessageUpdate().
			AddEmbeds(cmd.getEmbed(menuName)).
			AddComponents(cmd.GetSelect(menuName)...)),
	)
	if err != nil {
		event.Client().Logger.Error("Failed to update message", "menu", "help", "err", err)
	}

	return nil
}
