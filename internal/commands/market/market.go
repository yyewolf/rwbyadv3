// Package market is /market: putting cards up for sale from Discord. Buying
// and bidding happen on the website, which /market link points to.
package market

import (
	"net/url"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/auctions"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/listings"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
)

const (
	commandName        = "market"
	commandDescription = "Sell your cards, and find where to buy others"
)

func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{MarketCommand(deps)}
}

// MarketCommand builds /market. Build it once: the auctions part registers
// its end job worker.
func MarketCommand(deps *deps.Deps) builder.Command {
	l := listings.New(deps)
	a := auctions.New(deps)

	return builder.Command{
		Menu: "Market",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "link",
					Description: "Open the market website, to buy cards and bid on auctions",
				},
				l.Group(),
				a.Group(),
			},
		},
		Register: func(r handler.Router) {
			r.Command("/market/link", func(event *handler.CommandEvent) error {
				return link(deps, event)
			})
			l.Register(r)
			a.Register(r)
		},
	}
}

// link answers with a button to the market website.
func link(deps *deps.Deps, event *handler.CommandEvent) error {
	target, err := MarketURL(deps.Config.App.BaseURI)
	if err != nil {
		return err
	}

	embed := ui.Embed(deps, "Market").
		WithDescriptionf("Buy cards and bid on auctions on the website. Sell yours with %s or %s.",
			deps.CommandMention("market listings add"), deps.CommandMention("market auctions add"))

	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(embed).
		AddActionRow(discord.NewLinkButton("Open the market", target)).
		WithEphemeral(true)))
}

// MarketURL is the market page of the website at baseURI.
func MarketURL(baseURI string) (string, error) {
	return url.JoinPath(baseURI, "/market/")
}
