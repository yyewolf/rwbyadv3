package auctions

import (
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/announce"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// Add asks the seller to confirm: an auction cannot be called off.
func (a *Auctions) Add(event *handler.CommandEvent) error {
	currentPlayer, err := a.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	data := event.SlashCommandInteractionData()

	card, err := cardref.Find(event.Ctx, a.deps.DB, currentPlayer.ID, data.String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	duration := data.Int("duration")

	// The confirmation carries the card itself: the n-th card in the
	// inventory may have changed by the time the player confirms.
	return a.addConfirmation.AskForConfirmation(
		event,
		utils.Joinln(
			fmt.Sprintf("Card: `%s`", card.FullString()),
			fmt.Sprintf("Duration: %s", durationName(duration)),
			"Are you sure that you want to put this card into auction ? This is **irreversible**.",
		),
		fmt.Sprintf(addConfirmationFormat, card.ID, duration),
	)
}

func (a *Auctions) confirmed(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	currentPlayer, err := a.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Sorry, this confirmation is no longer valid...").
			WithEphemeral(true),
		)
	}

	card, err := a.deps.DB.Cards.
		Where(
			ant.Eq(&models.Cards.ID, cardID),
			ant.Eq(&models.Cards.PlayerID, currentPlayer.ID),
			ant.Eq(&models.Cards.Available, true),
		).
		Single(event.Ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have this card available anymore...").
				WithEphemeral(true),
			)
		}
		return err
	}

	duration, err := strconv.Atoi(event.Vars["duration"])
	if err != nil || !a.durationOffered(duration) {
		return event.CreateMessage(ui.Ephemeral("Sorry, this confirmation is no longer valid..."))
	}

	var auction *models.Auction

	guild := guildID(event)

	err = a.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		endsAt := time.Now().Add(durationOf(duration))

		auction = &models.Auction{PlayerID: currentPlayer.ID, CardID: card.ID, EndsAt: endsAt, GuildID: guild}

		err := tx.Auctions.Insert(event.Ctx, auction)
		if err != nil {
			return err
		}

		if currentPlayer.IsSelected(card.ID) {
			err = tx.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, nil))
			if err != nil {
				return err
			}
		}

		card.Metadata.Location = "auctions"

		// Still mine and available? A trade accepted since the card was
		// loaded would otherwise leave it auctioned by its old owner.
		err = tx.ClaimCard(event.Ctx, card.ID, currentPlayer.ID,
			ant.Set(&models.Cards.Metadata, card.Metadata),
			ant.Set(&models.Cards.Available, false),
		)
		if err != nil {
			return err
		}

		// Schedule end
		err = a.scheduleAuctionEnd(event.Ctx, auction.ID, auction.EndsAt)
		if err != nil {
			return err
		}

		return nil
	})
	if errors.Is(err, models.ErrCardUnavailable) {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Sorry, you do not have this card available anymore...").
			WithEphemeral(true),
		)
	}
	if err != nil {
		return err
	}

	a.deps.Events.Send(events.NewAuction, auction.ID)

	// The auction is live: announce it in the server it started from. A
	// DM start or a server without market announcements gets nothing, and
	// a failed announcement must not fail the auction.
	announce.Market(event.Ctx, a.deps, auction.GuildID,
		discord.NewMessageCreate().WithContent(
			fmt.Sprintf("%s put %s up for auction, ends <t:%d:R>",
				mention(auction.PlayerID), cardName(card), auction.EndsAt.Unix()),
		),
	)

	return event.CreateMessage(ui.Ephemeral(fmt.Sprintf(
		"**%s** is up for auction, it ends <t:%d:R>.", card.FullString(), auction.EndsAt.Unix())))
}
