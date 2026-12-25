// Package auctions is /market auctions: timed sales to the highest bidder.
package market

import (
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui/confirmation"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/market"
)

// Custom ids. They predate /market: messages already sent still carry them.
const (
	addConfirmationId     = "auctions/add/{card_id}/{duration}/confirmation"
	addConfirmationFormat = "auctions/add/%s/%d/confirmation"

	auctionsPageID = "auctions/list/{player_id}/{page}/{action}"
	pageFormat     = "/auctions/list/%s/%d/%s"
)

// testDuration is the one-minute auction, offered outside prod only so an
// auction can be run to its end while testing.
const testDuration = 0

// durations are the auction lengths offered, in hours.
var durations = []discord.ApplicationCommandOptionChoiceInt{
	{Name: "12 hours", Value: 12},
	{Name: "a day", Value: 24},
	{Name: "two days", Value: 24 * 2},
	{Name: "three days", Value: 24 * 3},
	{Name: "a week", Value: 24 * 7},
}

var testChoice = discord.ApplicationCommandOptionChoiceInt{Name: "1 minute (testing)", Value: testDuration}

type Auctions struct {
	deps   *deps.Deps
	market *market.Service

	addConfirmation *confirmation.Handler
}

// newAuctions builds the auctions part of /market.
func newAuctions(deps *deps.Deps) *Auctions {
	a := &Auctions{deps: deps, market: market.New(deps)}
	a.addConfirmation = confirmation.NewHandler(deps, addConfirmationId, a.confirmed)
	return a
}

// choices are the durations offered in this mode.
func (a *Auctions) choices() []discord.ApplicationCommandOptionChoiceInt {
	if a.deps.Config.Mode == env.Prod {
		return durations
	}
	return append([]discord.ApplicationCommandOptionChoiceInt{testChoice}, durations...)
}

// durationOffered tells whether hours is one of the durations offered: a
// confirmation button's id could carry anything.
func (a *Auctions) durationOffered(hours int) bool {
	for _, c := range a.choices() {
		if c.Value == hours {
			return true
		}
	}
	return false
}

func durationOf(hours int) time.Duration {
	if hours == testDuration {
		return time.Minute
	}
	return time.Duration(hours) * time.Hour
}

func durationName(hours int) string {
	for _, c := range append(durations, testChoice) {
		if c.Value == hours {
			return c.Name
		}
	}
	return fmt.Sprintf("%d hours", hours)
}

// Group is the /market auctions subcommand group.
func (a *Auctions) Group() *discord.ApplicationCommandOptionSubCommandGroup {
	return &discord.ApplicationCommandOptionSubCommandGroup{
		Name:        "auctions",
		Description: "Sell cards to the highest bidder",
		Options: []discord.ApplicationCommandOptionSubCommand{
			{
				Name:        "add",
				Description: "Put a card up for auction",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "card",
						Description: "Which card do you want to auction ? A number, or latest.",
						Required:    true,
					},
					discord.ApplicationCommandOptionInt{
						Name:        "duration",
						Description: "How long should the auction run for ?",
						Required:    true,
						Choices:     a.choices(),
					},
				},
			},
			{
				Name:        "view",
				Description: "See your running auctions and their best bids",
			},
		},
	}
}

func (a *Auctions) Register(r handler.Router) {
	r.Command("/market/auctions/add", a.Add)
	r.Command("/market/auctions/view", a.View)
	r.ButtonComponent("/"+auctionsPageID, a.Turn)
	a.addConfirmation.SetupMux(r)
}

// guildID returns the server the interaction ran in, or nil in a DM.
func guildID(event *handler.ComponentEvent) *string {
	if id := event.GuildID(); id != nil {
		s := id.String()
		return &s
	}
	return nil
}
