package confirmation

import (
	"fmt"
	"math/rand"
	"path"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
)

type Handler struct {
	deps *deps.Deps

	prefix   string
	callback handler.ButtonComponentHandler
}

func NewHandler(deps *deps.Deps, prefix string, callback handler.ButtonComponentHandler) *Handler {
	return &Handler{
		deps:     deps,
		prefix:   prefix,
		callback: callback,
	}
}

func (c *Handler) SetupMux(r handler.Router) {
	r.ButtonComponent(path.Join("/", c.prefix, "/ok"), c.HandleOk)

	r.ButtonComponent(path.Join("/", c.prefix, "/not_ok/{i}"), c.HandleNotOk)
}

var emojis = []*discord.Emoji{
	{
		Name: "🐶",
	},
	{
		Name: "🐱",
	},
	{
		Name: "🐭",
	},
	{
		Name: "🐼",
	},
}

// AskForConfirmation answers the interaction, a slash command or a component
// such as the /info card menu, with the emoji confirmation.
func (c *Handler) AskForConfirmation(e ui.Replier, danger string, prefix string) error {
	var correct = rand.Intn(len(emojis))

	var buttons []discord.ActionRowSubComponent

	for i, emoji := range emojis {
		customID := buttonID(prefix, i, correct)

		buttons = append(buttons,
			discord.
				NewSecondaryButton("", customID).
				WithEmoji(discord.ComponentEmoji{
					Name: emoji.Name,
				}),
		)
	}

	row := discord.NewActionRow(buttons...)

	return e.CreateMessage(
		embedv2.Apply(discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Confirmation").
					WithDescription(
						strings.Join([]string{
							danger,
							"",
							fmt.Sprintf("You must click on %s to continue.", emojis[correct].Name),
						}, "\n"),
					).
					WithColor(c.deps.Config.App.BotColor).
					WithEmbedFooter(c.deps.Footer()),
			).
			AddComponents(row)),
	)
}

// buttonID is the custom id of the i-th emoji button. It starts with a slash
// like the routes SetupMux registers: disgo drops custom ids without one, so
// the buttons would never reach a handler.
func buttonID(prefix string, i, correct int) string {
	if i == correct {
		return path.Join("/", prefix, "ok")
	}
	return path.Join("/", prefix, fmt.Sprintf("not_ok/%d", i))
}

func (c *Handler) HandleOk(data discord.ButtonInteractionData, e *handler.ComponentEvent) error {
	return c.callback(data, e)
}

func (c *Handler) HandleNotOk(data discord.ButtonInteractionData, e *handler.ComponentEvent) error {
	return e.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Nope").
					WithDescription("You did not click the correct emoji !").
					WithColor(c.deps.Config.App.BotColor).
					WithEmbedFooter(c.deps.Footer()),
			).
			WithEphemeral(true),
	)
}
