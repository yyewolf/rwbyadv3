package open

import (
	"errors"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

var (
	errBoxGone = errors.New("loot box was opened meanwhile")
	errNoSlots = errors.New("no available slots in the backpack")
)

const (
	commandName        = "open"
	commandDescription = "Open a lootbox"

	componentId    = "/open/{player_id}/{box_type}"
	componentIdFmt = "/open/%s/%s"
)

type openCommand struct {
	deps *deps.Deps
}

func OpenCommand(deps *deps.Deps) builder.Command {
	var cmd openCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Boxes",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *openCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes)
	if err != nil {
		return err
	}

	components := cmd.generator(currentPlayer)

	return event.CreateMessage(discord.NewMessageCreate().
		WithComponents(components...),
	)
}

func (cmd *openCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	boxType := models.LootBoxType(event.Vars["box_type"])

	if playerID != event.User().ID.String() {
		return nil
	}

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes, models.WithSelectedCard)
	if err != nil {
		return err
	}

	currentLootbox, err := cmd.deps.DB.LootBoxes.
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
		return err
	}

	event.DeferUpdateMessage()

	var newCard *models.Card

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// Claim the box first: a second click finds it gone.
		n, err := tx.LootBoxes.Where(ant.Eq(&models.LootBoxes.ID, currentLootbox.ID)).Delete(event.Ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return errBoxGone
		}

		// Hold the player's row so slots cannot fill under this open.
		currentPlayer, err = tx.Players.
			Where(ant.Eq(&models.Players.ID, currentPlayer.ID)).
			IncludeOne(&models.Players.SelectedCard).
			ForUpdate().
			Single(event.Ctx)
		if err != nil {
			return err
		}

		count, err := tx.PlayerCards(currentPlayer.ID).Count(event.Ctx)
		if err != nil {
			return err
		}

		if currentPlayer.MaxSlots(cmd.deps.Config.App.BackpackSize)-count-currentPlayer.BackpackReservedSlots <= 0 {
			return errNoSlots
		}

		switch currentLootbox.Type {
		case models.LootBoxClassic:
			newCard = lootbox.NormalLootBox.PickFrom(currentLootbox, cards.Cards)
		case models.LootBoxClassicGrimm:
			newCard = lootbox.ClassicGrimmLootBox.PickFrom(currentLootbox, cards.Cards)
		case models.LootBoxRare:
			newCard = lootbox.RareLootBox.PickFrom(currentLootbox, cards.Cards)
		case models.LootBoxRareGrimm:
			newCard = lootbox.RareGrimmLootBox.PickFrom(currentLootbox, cards.Cards)
		case models.LootBoxLimited:
			newCard = lootbox.LimitedLootBox.PickFrom(currentLootbox, cards.Cards)
		case models.LootBoxSpecial:
			newCard = lootbox.SpecialLootBox.PickFrom(currentLootbox, cards.Cards)
		}

		newCard.PlayerID = event.User().ID.String()

		newCard.Position = float64(count)

		err = tx.Cards.Insert(event.Ctx, newCard)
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
	switch {
	case errors.Is(err, errBoxGone):
		_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
			WithContent("You don't have any more of these loot boxes :(").
			WithEphemeral(true),
		)
		return err
	case errors.Is(err, errNoSlots):
		_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
			WithContent("You don't have any available slots in your backpack :(").
			WithEphemeral(true),
		)
		return err
	}
	if err != nil {
		return err
	}

	slog.Info("new card created from lootbox", "card_string", newCard.FullString())

	embedFile, embed, _ := newCard.Message()
	embed.Footer = cmd.deps.Footer()

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		WithFiles(embedFile).
		WithEmbeds(embed),
	)
	if err != nil {
		slog.Error("error sending followup message", "err", err)
	}

	currentPlayer, err = cmd.deps.DB.Players.
		Where(ant.Eq(&models.Players.ID, currentPlayer.ID)).
		Include(&models.Players.Lootboxes).
		Single(event.Ctx)
	if err == nil {
		event.UpdateInteractionResponse(
			discord.NewMessageUpdate().
				AddComponents(cmd.generator(currentPlayer)...),
		)
	}

	return err
}
