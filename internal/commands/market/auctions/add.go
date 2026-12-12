package auctions

import (
	"fmt"
	"strconv"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

func (cmd *auctionsCommand) AddAuction(logger *logrus.Entry, event *handler.CommandEvent) error {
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

	duration := int64(event.SlashCommandInteractionData().Int("duration"))

	return cmd.addConfirmation.AskForConfirmation(
		event,
		utils.Joinln(
			fmt.Sprintf("Card: `%s`", card.FullString()),
			"Are you sure that you want to put this card into auction ? This is **irreversible**.",
		),
		fmt.Sprintf(addConfirmationFormat, want, duration),
	)
}

func (cmd *auctionsCommand) AddAuctionAfterValidation(logger *logrus.Entry, data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	want, _ := strconv.Atoi(event.Vars["want"])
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
		return utils.ComponentError(logger, event, err)
	}

	duration, _ := strconv.ParseInt(event.Vars["duration"], 10, 64)

	var auction *models.Auction

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		endsAt := time.Now().Add(time.Duration(duration) * time.Hour)
		if duration == 0 {
			endsAt = time.Now().Add(time.Minute)
		}

		auction = &models.Auction{PlayerID: currentPlayer.ID, CardID: card.ID, EndsAt: endsAt}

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

		err = tx.UpdateCard(event.Ctx, card.ID,
			ant.Set(&models.Cards.Metadata, card.Metadata),
			ant.Set(&models.Cards.Available, false),
		)
		if err != nil {
			return err
		}

		// Schedule end
		err = cmd.scheduleAuctionEnd(event.Ctx, auction.ID, auction.EndsAt)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return utils.ComponentError(logger, event, err)
	}

	utils.App.DispatchNewAuction(cmd.app, auction.ID)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Auctions").
					WithDescription("Your auction has been sent !").
					WithColor(cmd.app.Config().App.BotColor).
					WithEmbedFooter(cmd.app.Footer()),
			).
			WithEphemeral(true),
	)
}
