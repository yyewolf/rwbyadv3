package listings

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (cmd *listingsCommand) RemoveListing(event *handler.CommandEvent) error {
	p, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	want := event.SlashCommandInteractionData().Int("card")
	if want < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please select a listing number greater than 0...").
			WithEphemeral(true),
		)
	}

	listing, err := cmd.deps.DB.Listings.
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
		return err
	}

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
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
		return err
	}

	cmd.deps.Events.Send(events.RemoveListing, listing.ID)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithContentf("You have successfully removed the listing for **%s**.", listing.Card.FullString()).
			WithEphemeral(true),
	)
}
