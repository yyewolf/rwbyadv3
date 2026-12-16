package auctions

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils/confirmation"
)

const (
	commandName        = "auctions"
	commandDescription = "Auctions"

	addConfirmationId     = "auctions/add/{card_id}/{duration}/confirmation"
	addConfirmationFormat = "auctions/add/%s/%d/confirmation"

	componentId            = "auctions/list/{player_id}/{page}/{action}"
	componentFormat        = "/auctions/list/%s/%d/%s"
	componentActionPrev    = "prev"
	componentActionRefresh = "refresh"
	componentActionNext    = "next"
)

type auctionsCommand struct {
	deps *deps.Deps

	addConfirmation *confirmation.Handler
}

// scheduleOpenEnds queues an end job for every open auction.
func (cmd *auctionsCommand) scheduleOpenEnds(ctx context.Context) {
	auctions, err := cmd.deps.DB.Auctions.All(ctx)
	if err != nil {
		slog.Error("could not list the open auctions to schedule their ends", "err", err)
		return
	}

	for _, auction := range auctions {
		if err := cmd.scheduleAuctionEnd(ctx, auction.ID, auction.EndsAt); err != nil {
			slog.Error("could not schedule the end of an auction", "err", err, "auction_id", auction.ID)
		}
	}
}

func AuctionsCommand(deps *deps.Deps) builder.Command {
	var cmd auctionsCommand

	cmd.deps = deps
	river.AddWorker(deps.Workers, &auctionEndWorker{cmd: &cmd})

	// A database kept from before the bot ran its own job queue still has
	// open auctions, and none of them has an end job: queue them again;
	// unique inserts skip the ones that already have one. Without a
	// database (the command validation test) there is nothing to queue.
	if deps.DB != nil {
		cmd.scheduleOpenEnds(context.Background())
	}

	cmd.addConfirmation = confirmation.NewHandler(deps, addConfirmationId, cmd.AddAuctionAfterValidation)

	return builder.Command{
		Menu: "Market",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "add",
					Description: "Add a listing to the market",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "card",
							Description: "Which card do you want to sell ?",
							MinValue:    new(0),
							Required:    true,
						},
						discord.ApplicationCommandOptionInt{
							Name:        "duration",
							Description: "How much time should the auction run for ?",
							Required:    true,
							Choices: []discord.ApplicationCommandOptionChoiceInt{
								{
									Name:  "1 minute",
									Value: 0,
								},
								{
									Name:  "12 hours",
									Value: 12,
								},
								{
									Name:  "a day",
									Value: 24,
								},
								{
									Name:  "two days",
									Value: 24 * 2,
								},
								{
									Name:  "three days",
									Value: 24 * 3,
								},
								{
									Name:  "a week",
									Value: 24 * 7,
								},
							},
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "list",
					Description: "List all the listings in the market",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/auctions/add", cmd.AddAuction)
			r.Command("/auctions/list", cmd.GetAuctions)
			r.ButtonComponent("/"+componentId, cmd.HandleGetAuctionsInteraction)
			cmd.addConfirmation.SetupMux(r)
		},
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
