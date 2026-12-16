package inventory

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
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
			r.ButtonComponent("/"+favoriteComponentId, cmd.paginator.turn(deps, favoritesView, onlyFavorites))
		},
	}
}

func (cmd *favoriteCommand) add(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cmd.resolveCard(event, currentPlayer)
	if card == nil || err != nil {
		return err // nil card: the player was told what was wrong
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

	card, err := cmd.resolveCard(event, currentPlayer)
	if card == nil || err != nil {
		return err // nil card: the player was told what was wrong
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
	return cmd.paginator.show(cmd.deps, favoritesView, event, &Filters{Favorites: true})
}

// onlyFavorites pins the favorites view to favorites, whatever the custom id
// says.
func onlyFavorites(filters *Filters) *Filters {
	if filters == nil {
		filters = &Filters{}
	}
	filters.Favorites = true
	return filters
}

// resolveCard reads the card option of a favorite subcommand and resolves it
// in the player's inventory. A nil card with a nil error means the player
// got the reference wrong and was told so.
func (cmd *favoriteCommand) resolveCard(event *handler.CommandEvent, currentPlayer *models.Player) (*models.Card, error) {
	card, err := cardref.Find(event.Ctx, cmd.deps.DB, currentPlayer.ID, event.SlashCommandInteractionData().String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return nil, event.CreateMessage(ui.Ephemeral(msg))
	}
	return card, err
}
