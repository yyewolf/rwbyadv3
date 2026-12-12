package open

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "open"
	commandDescription = "Open a lootbox"

	componentId    = "/open/{player_id}/{box_type}"
	componentIdFmt = "/open/%s/%s"
)

type openCommand struct {
	app interfaces.App
}

func OpenCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd openCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				app,
				cmd.HandleCommand,
				builder.WithPlayer(),
				builder.WithPlayerLootBoxes(),
			))

			h.ButtonComponent(componentId, builder.WithContextD(
				app,
				cmd.HandleInteraction,
				builder.WithPlayer(),
				builder.WithPlayerLootBoxes(),
				builder.WithPlayerSelectedCard(),
			))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *openCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	components := cmd.generator(currentPlayer)

	return event.CreateMessage(discord.NewMessageCreate().
		WithComponents(components),
	)
}

func (cmd *openCommand) HandleInteraction(logger *logrus.Entry, data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	boxType := models.LootBoxType(event.Vars["box_type"])

	if playerID != event.User().ID.String() {
		return nil
	}

	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	currentLootbox, err := cmd.app.Db().LootBoxes.
		Where(
			ant.Eq(&models.LootBoxes.PlayerID, currentPlayer.ID),
			ant.Eq(&models.LootBoxes.Type, boxType),
		).
		OrderBy(&models.LootBoxes.CreatedAt).
		First(event.Ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You don't have any more of these loot boxes :(").
				WithEphemeral(true),
			)
		}
		return utils.ComponentError(logger, event, err)
	}

	// Check for available slots
	if utils.Players.AvailableSlots(currentPlayer) == 0 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("You don't have any available slots in your backpack :(").
			WithEphemeral(true),
		)
	}

	event.DeferUpdateMessage()

	var newCard *models.Card

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		err = tx.LootBoxes.DeleteByID(event.Ctx, currentLootbox.ID)
		if err != nil {
			return err
		}

		switch currentLootbox.Type {
		case models.LootBoxClassic:
			newCard = lootbox.NormalLootBox.PickCard(cards.Cards)
		case models.LootBoxRare:
			newCard = lootbox.RareLootBox.PickCard(cards.Cards)
		case models.LootBoxLimited:
			newCard = lootbox.LimitedLootBox.PickCard(cards.Cards)
		case models.LootBoxSpecial:
			newCard = lootbox.SpecialLootBox.PickCard(cards.Cards)
		}

		newCard.PlayerID = event.User().ID.String()

		count, err := tx.PlayerCards(currentPlayer.ID).Count(event.Ctx)
		if err != nil {
			return err
		}

		newCard.Position = float64(count)

		err = tx.Cards.Insert(event.Ctx, newCard)
		if err != nil {
			return err
		}

		newCard.Stats = newCard.GenerateStats()

		err = tx.CardStats.Insert(event.Ctx, newCard.Stats)
		if err != nil {
			return err
		}

		// If user does not have a selected card, this is it :
		if currentPlayer.SelectedCard == nil {
			err = tx.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.SelectedCardID, &newCard.ID))
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return utils.ComponentError(logger, event, err)
	}

	logrus.WithField("card_string", newCard.FullString()).Info("new card created from lootbox")

	embedFile, embed, _ := newCard.Message()
	embed.Footer = cmd.app.Footer()

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		WithFiles(embedFile).
		WithEmbeds(embed),
	)
	if err != nil {
		logrus.WithError(err).Error("error sending followup message")
	}

	currentPlayer, err = cmd.app.Db().Players.
		Where(ant.Eq(&models.Players.ID, currentPlayer.ID)).
		Include(&models.Players.Lootboxes).
		Single(event.Ctx)
	if err == nil {
		event.UpdateInteractionResponse(
			discord.NewMessageUpdate().
				AddComponents(cmd.generator(currentPlayer)),
		)
	}

	return err
}
