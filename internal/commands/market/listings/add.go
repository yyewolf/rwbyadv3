package listings

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

func (cmd *listingsCommand) AddListing(logger *logrus.Entry, event *handler.CommandEvent) error {
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a card number greater than 0...").
			WithEphemeral(true),
		)
	}

	card, err := cmd.app.Db().AvailableCard(event.Ctx, currentPlayer.ID, want)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a card with this number...").
				WithEphemeral(true),
			)
		}
		return utils.CommandError(logger, event, err)
	}

	price := int64(event.SlashCommandInteractionData().Int("price"))

	listing := &models.Listing{PlayerID: currentPlayer.ID, CardID: card.ID, Price: price}

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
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

		err = tx.UpdateCard(event.Ctx, card.ID,
			ant.Set(&models.Cards.Metadata, card.Metadata),
			ant.Set(&models.Cards.Available, false),
		)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	utils.App.DispatchNewListing(cmd.app, listing.ID)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Listings").
					WithDescription("Your listing has been sent !").
					WithColor(cmd.app.Config().App.BotColor).
					WithEmbedFooter(cmd.app.Footer()),
			).
			WithEphemeral(true),
	)
}
