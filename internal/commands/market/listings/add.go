package listings

import (
	"errors"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (cmd *listingsCommand) AddListing(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a card number greater than 0...").
			WithEphemeral(true),
		)
	}

	card, err := cmd.deps.DB.AvailableCard(event.Ctx, currentPlayer.ID, want)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a card with this number...").
				WithEphemeral(true),
			)
		}
		return err
	}

	price := int64(event.SlashCommandInteractionData().Int("price"))

	listing := &models.Listing{PlayerID: currentPlayer.ID, CardID: card.ID, Price: price}

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		err := tx.Listings.Insert(event.Ctx, listing)
		if err != nil {
			return err
		}

		if currentPlayer.IsSelected(card.ID) {
			err = tx.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, nil))
			if err != nil {
				return err
			}
		}

		card.Metadata.Location = "listings"

		// Still mine and available? A trade accepted since the card was
		// loaded would otherwise leave it listed by its old owner.
		err = tx.ClaimCard(event.Ctx, card.ID, currentPlayer.ID,
			ant.Set(&models.Cards.Metadata, card.Metadata),
			ant.Set(&models.Cards.Available, false),
		)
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

	cmd.deps.Events.Send(events.NewListing, listing.ID)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Listings").
					WithDescription("Your listing has been sent !").
					WithColor(cmd.deps.Config.App.BotColor).
					WithEmbedFooter(cmd.deps.Footer()),
			).
			WithEphemeral(true),
	)
}
