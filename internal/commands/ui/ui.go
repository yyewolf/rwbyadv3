// Package ui holds what the chat commands share to look and behave alike:
// the bot's embed, ephemeral replies, and paginated listings.
package ui

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
)

// Embed starts an embed in the bot's look: its color and footer.
func Embed(d *deps.Deps, title string) discord.Embed {
	return discord.NewEmbed().
		WithTitle(title).
		WithColor(d.Config.App.BotColor).
		WithEmbedFooter(d.Footer())
}

// Replier is an interaction a reply can answer, whichever kind it is: a
// slash command or a component.
type Replier interface {
	CreateMessage(messageCreate discord.MessageCreate, opts ...rest.RequestOpt) error
}

// Ephemeral is a plain reply only the player who ran the command sees.
func Ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}

// Reply answers a command with embeds and optional components.
func Reply(event *handler.CommandEvent, embed discord.Embed, components ...discord.LayoutComponent) error {
	msg := discord.NewMessageCreate().AddEmbeds(embed)
	if len(components) > 0 {
		msg = msg.AddComponents(components...)
	}
	return event.CreateMessage(embedv2.Apply(msg))
}

// OwnsMenu tells whether the player pressing a menu button is the one it was
// made for. Someone else is told so, privately, and the menu is left alone.
func OwnsMenu(event *handler.ComponentEvent, playerID string) (bool, error) {
	if event.User().ID.String() == playerID {
		return true, nil
	}
	return false, event.CreateMessage(Ephemeral("This menu is not yours: run the command yourself to get one."))
}
