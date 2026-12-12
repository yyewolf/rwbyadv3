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

func (cmd *listingsCommand) RemoveListing(logger *logrus.Entry, event *handler.CommandEvent) error {
	p := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a listing number greater than 0...").
			WithEphemeral(true),
		)
	}

	listing, err := cmd.app.Db().Listings.
		Where(ant.Eq(&models.Listings.PlayerID, p.ID)).
		OrderBy(&models.Listings.CreatedAt).
		Offset(want - 1).
		IncludeOne(&models.Listings.Card).
		First(event.Ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a listing with this number...").
				WithEphemeral(true),
			)
		}
		return utils.CommandError(logger, event, err)
	}

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		listing.Card.Metadata.Location = "inventory"

		err := tx.UpdateCard(event.Ctx, listing.CardID,
			ant.Set(&models.Cards.Available, true),
			ant.Set(&models.Cards.Metadata, listing.Card.Metadata),
		)
		if err != nil {
			return err
		}

		return tx.Listings.DeleteByID(event.Ctx, listing.ID)
	})
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	utils.App.DispatchRemoveListing(cmd.app, listing.ID)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithContentf("You have successfully removed the listing for **%s**.", listing.Card.FullString()).
			WithEphemeral(true),
	)
}
