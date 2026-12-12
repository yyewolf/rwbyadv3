package trades

import (
	"net/url"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

func (cmd *tradesCommand) Start(event *handler.CommandEvent) error {
	target := event.SlashCommandInteractionData().User("with")

	uri, err := url.Parse(cmd.app.Config().App.BaseURI)
	if err != nil {
		return err
	}
	uri.Path, _ = url.JoinPath(uri.Path, "/trade/")
	query := uri.Query()
	query.Set("playerId", target.ID.String())
	uri.RawQuery = query.Encode()

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContent("Click the button to trade with " + target.Mention() + "!").
			AddActionRow(
				discord.NewLinkButton("View Trade", uri.String()),
			).
			WithEphemeral(true),
	)
}
