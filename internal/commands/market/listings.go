// Package listings is /market listings: fixed-price sales.
package market

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/market"
)

// listingsPageID is the custom id of the listings view's pagination buttons. It
// predates /market: messages already sent still carry it.
const listingsPageID = "listings/{player_id}/{page}/{action}"

type Listings struct {
	deps   *deps.Deps
	market *market.Service
}

func newListings(deps *deps.Deps) *Listings {
	return &Listings{deps: deps, market: market.New(deps)}
}

// Group is the /market listings subcommand group.
func (l *Listings) Group() *discord.ApplicationCommandOptionSubCommandGroup {
	return &discord.ApplicationCommandOptionSubCommandGroup{
		Name:        "listings",
		Description: "Sell cards at a fixed price",
		Options: []discord.ApplicationCommandOptionSubCommand{
			{
				Name:        "add",
				Description: "Put a card up for sale at a fixed price",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "card",
						Description: "Which card do you want to sell ? A number, or latest.",
						Required:    true,
					},
					discord.ApplicationCommandOptionInt{
						Name:        "price",
						Description: "At what price do you wish to sell it ?",
						MinValue:    new(1),
						Required:    true,
					},
				},
			},
			{
				Name:        "remove",
				Description: "Take one of your listings off the market",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionInt{
						Name:        "listing",
						Description: "Which listing, by its number in /market listings view ?",
						MinValue:    new(1),
						Required:    true,
					},
				},
			},
			{
				Name:        "view",
				Description: "See the cards you are selling",
			},
		},
	}
}

func (l *Listings) Register(r handler.Router) {
	r.Command("/market/listings/add", l.Add)
	r.Command("/market/listings/remove", l.Remove)
	r.Command("/market/listings/view", l.View)
	r.ButtonComponent("/"+listingsPageID, l.Turn)
}
