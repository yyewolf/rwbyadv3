package inventory

import (
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	favoriteCommandName        = "favorite"
	favoriteCommandDescription = "Manage your favorite cards"

	// favoriteComponentId carries the favorite list pagination, with the
	// same filter segment as the inventory one.
	favoriteComponentId = "favorites/{player_id}/{page}/{filters}/{action}"
)

type favoriteCommand struct {
	deps *deps.Deps

	paginator paginator
}

// FavoriteCommand returns /favorite: add, remove and list subcommands.
func FavoriteCommand(deps *deps.Deps) builder.Command {
	var cmd favoriteCommand

	cmd.deps = deps
	cmd.paginator = paginator{store: NewFiltersStore(filtersStoreTTL)}

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        favoriteCommandName,
			Description: favoriteCommandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "add",
					Description: "Add a card to your favorites",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "card",
							Description: "Which card do you want to favorite ? A number, or latest.",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "remove",
					Description: "Remove a card from your favorites",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "card",
							Description: "Which card do you want to unfavorite ? A number, or latest.",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "list",
					Description: "List your favorite cards",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/favorite/add", cmd.add)
			r.Command("/favorite/remove", cmd.unfavorite)
			r.Command("/favorite/list", cmd.list)
			r.ButtonComponent("/"+favoriteComponentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *favoriteCommand) add(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cmd.resolveCard(event, currentPlayer, "Please give the number of the card you wish to add to your favorites...")
	if err != nil {
		return err
	}

	favorited, err := cmd.deps.DB.IsCardFavorite(event.Ctx, currentPlayer.ID, card.ID)
	if err != nil {
		return err
	}
	if favorited {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("This card is already in your favorites.").
			WithEphemeral(true),
		)
	}

	err = cmd.deps.DB.CardFavorites.Insert(event.Ctx, &models.CardFavorite{
		PlayerID: currentPlayer.ID,
		CardID:   card.ID,
	})
	if err != nil {
		return err
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContentf("You have added the following card to your favorites :\n`%s`", card.FullString()).
		WithEphemeral(true),
	)
}

func (cmd *favoriteCommand) unfavorite(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cmd.resolveCard(event, currentPlayer, "Please give the number of the card you wish to remove from your favorites...")
	if err != nil {
		return err
	}

	favorited, err := cmd.deps.DB.IsCardFavorite(event.Ctx, currentPlayer.ID, card.ID)
	if err != nil {
		return err
	}
	if !favorited {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("This card is not in your favorites.").
			WithEphemeral(true),
		)
	}

	_, err = cmd.deps.DB.CardFavorites.
		Where(
			ant.Eq(&models.CardFavorites.PlayerID, currentPlayer.ID),
			ant.Eq(&models.CardFavorites.CardID, card.ID),
		).
		Delete(event.Ctx)
	if err != nil {
		return err
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContentf("You have removed the following card from your favorites :\n`%s`", card.FullString()).
		WithEphemeral(true),
	)
}

func (cmd *favoriteCommand) list(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	embed, components, err := generateCards(
		cmd.deps,
		inventoryUsername(event.User()),
		currentPlayer,
		0,
		&Filters{Favorites: true},
		favoritesView,
		&cmd.paginator,
	)
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(components),
	)
}

func (cmd *favoriteCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	playerID := event.Vars["player_id"]
	action := event.Vars["action"]
	page, _ := strconv.Atoi(event.Vars["page"])
	filters, _ := DecodeFilters(event.Vars["filters"], cmd.paginator.store)

	event.DeferUpdateMessage()
	if playerID != event.User().ID.String() {
		return nil
	}

	switch action {
	case componentActionNext:
		page++
	case componentActionPrev:
		page--
	default:
	}

	// This view only ever shows favorites, whatever the token says.
	if filters == nil {
		filters = &Filters{}
	}
	filters.Favorites = true

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	embed, components, err := generateCards(
		cmd.deps,
		inventoryUsername(event.User()),
		currentPlayer,
		page,
		filters,
		favoritesView,
		&cmd.paginator,
	)
	if err != nil {
		return err
	}

	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(embed).
			AddComponents(components),
	)
	return err
}

// resolveCard reads the card option of a favorite subcommand and resolves it
// in the player's inventory.
func (cmd *favoriteCommand) resolveCard(event *handler.CommandEvent, currentPlayer *models.Player, missingMessage string) (*models.Card, error) {
	ref, err := cardref.Parse(event.SlashCommandInteractionData().String("card"))
	if err != nil || ref.Empty() || ref.Number < 1 {
		return nil, event.CreateMessage(discord.NewMessageCreate().
			WithContent(missingMessage).
			WithEphemeral(true),
		)
	}

	card, err := cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, ref)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a card with this number...").
				WithEphemeral(true),
			)
		}
		return nil, err
	}

	return card, nil
}
