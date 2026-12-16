// Package auctions is /market auctions: timed sales to the highest bidder.
package auctions

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils/confirmation"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

// Custom ids. They predate /market: messages already sent still carry them.
const (
	addConfirmationId     = "auctions/add/{card_id}/{duration}/confirmation"
	addConfirmationFormat = "auctions/add/%s/%d/confirmation"

	pageID     = "auctions/list/{player_id}/{page}/{action}"
	pageFormat = "/auctions/list/%s/%d/%s"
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
	deps *deps.Deps

	addConfirmation *confirmation.Handler
}

// New builds the auctions part of /market and registers the auction end
// worker: call it once per process.
func New(deps *deps.Deps) *Auctions {
	a := &Auctions{deps: deps}

	river.AddWorker(deps.Workers, &auctionEndWorker{cmd: a})

	// A database kept from before the bot ran its own job queue still has
	// open auctions, and none of them has an end job: queue them again;
	// unique inserts skip the ones that already have one. Without a
	// database (the command validation test) there is nothing to queue.
	if deps.DB != nil {
		a.scheduleOpenEnds(context.Background())
	}

	a.addConfirmation = confirmation.NewHandler(deps, addConfirmationId, a.confirmed)

	return a
}

// choices are the durations offered in this mode.
func (a *Auctions) choices() []discord.ApplicationCommandOptionChoiceInt {
	if a.deps.Config.Mode == values.Prod {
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
	r.ButtonComponent("/"+pageID, a.Turn)
	a.addConfirmation.SetupMux(r)
}

// scheduleOpenEnds queues an end job for every open auction.
func (a *Auctions) scheduleOpenEnds(ctx context.Context) {
	auctions, err := a.deps.DB.Auctions.All(ctx)
	if err != nil {
		slog.Error("could not list the open auctions to schedule their ends", "err", err)
		return
	}

	for _, auction := range auctions {
		if err := a.scheduleAuctionEnd(ctx, auction.ID, auction.EndsAt); err != nil {
			slog.Error("could not schedule the end of an auction", "err", err, "auction_id", auction.ID)
		}
	}
}

// guildID returns the server the interaction ran in, or nil in a DM.
func guildID(event *handler.ComponentEvent) *string {
	if id := event.GuildID(); id != nil {
		s := id.String()
		return &s
	}
	return nil
}

// cardName is the card's definition name, or its type id when the library
// does not know the definition.
func cardName(card *models.Card) string {
	if def := card.Primitive(); def != nil {
		return def.Name
	}
	return card.CardType
}

// mention renders a user mention: announcements show it, they never ping.
func mention(playerID string) string {
	return "<@" + playerID + ">"
}
