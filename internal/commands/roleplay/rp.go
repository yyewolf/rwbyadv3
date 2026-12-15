package roleplay

import (
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	rpName        = "rp"
	rpDescription = "Say something as one of your cards"

	// maxRPMessageLength is Discord's message limit: the option clamps it.
	maxRPMessageLength = 2000

	// maxAutocompleteChoices is Discord's autocomplete limit.
	maxAutocompleteChoices = 25
)

var (
	// errNotYourCard is returned when the card named in the command is not
	// one of the player's own cards.
	errNotYourCard = errors.New("roleplay: that card is not one of yours")
	// errNoSelectedCard is returned when the player named no card and has
	// none selected.
	errNoSelectedCard = errors.New("roleplay: select a card with /select first")
)

type rpCommand struct {
	deps *deps.Deps
}

// RPCommand builds the /rp command.
func RPCommand(deps *deps.Deps) builder.Command {
	var cmd rpCommand

	cmd.deps = deps

	return builder.Command{
		Menu: menuName,
		Create: discord.SlashCommandCreate{
			Name:        rpName,
			Description: rpDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "message",
					Description: "What does your card say ?",
					Required:    true,
					MaxLength:   new(maxRPMessageLength),
				},
				discord.ApplicationCommandOptionString{
					Name:         "card",
					Description:  "Which card speaks ? Default: your selected card",
					Autocomplete: true,
				},
				discord.ApplicationCommandOptionAttachment{
					Name:        "image",
					Description: "An image to show with the message",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/rp", cmd.HandleCommand)
			r.Autocomplete("/rp", cmd.AutocompleteCard)
		},
	}
}

// chooseCard picks the card /rp speaks as: the card the player named, else
// their selected card. An explicit id must be one of the player's own cards.
func chooseCard(player *models.Player, cardID string) (*models.Card, error) {
	if cardID != "" {
		id, err := uuid.Parse(cardID)
		if err != nil {
			return nil, errNotYourCard
		}
		for i := range player.Cards {
			if player.Cards[i].ID == id {
				return &player.Cards[i], nil
			}
		}
		return nil, errNotYourCard
	}

	if player.SelectedCard == nil {
		return nil, errNoSelectedCard
	}
	return player.SelectedCard, nil
}

// autocompleteCard suggests the player's own cards, newest inventory order.
func (cmd *rpCommand) AutocompleteCard(event *handler.AutocompleteEvent) error {
	if focused := event.Data.Focused(); focused.Name != "card" {
		return event.AutocompleteResult([]discord.AutocompleteChoice{})
	}

	owned, err := cmd.deps.DB.PlayerCards(event.User().ID.String()).All(event.Ctx)
	if err != nil {
		return err
	}

	query := strings.ToLower(event.Data.String("card"))

	choices := make([]discord.AutocompleteChoice, 0, maxAutocompleteChoices)
	for _, card := range owned {
		def := card.Primitive()
		if def == nil {
			continue
		}
		if !strings.Contains(strings.ToLower(def.Name), query) {
			continue
		}
		choices = append(choices, discord.AutocompleteChoiceString{
			Name:  fmt.Sprintf("%s level %d", def.Name, card.Level),
			Value: card.ID.String(),
		})
		if len(choices) == maxAutocompleteChoices {
			break
		}
	}

	return event.AutocompleteResult(choices)
}

func (cmd *rpCommand) HandleCommand(event *handler.CommandEvent) error {
	data := event.SlashCommandInteractionData()

	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID,
		models.WithCards,
		models.WithSelectedCard,
	)
	if err != nil {
		return err
	}

	card, err := chooseCard(player, data.String("card"))
	if err != nil {
		switch {
		case errors.Is(err, errNotYourCard):
			return event.CreateMessage(ephemeral("That card is not one of yours..."))
		case errors.Is(err, errNoSelectedCard):
			return event.CreateMessage(ephemeral("Select a card first, or name one with the card option."))
		}
		return err
	}

	def := card.Primitive()
	if def == nil {
		return event.CreateMessage(ephemeral("That card cannot speak right now..."))
	}

	embed := discord.NewEmbed().
		WithTitlef("%s says:", def.Name).
		WithDescription(data.String("message")).
		WithThumbnail(cards.IconURI(cmd.deps.Config.App.BaseURI, card.CardType)).
		WithColor(card.RarityToColor())

	// Only image attachments make sense inside an embed.
	if attachment, ok := data.OptAttachment("image"); ok &&
		attachment.ContentType != nil && strings.HasPrefix(*attachment.ContentType, "image/") {
		embed = embed.WithImage(attachment.URL)
	}

	user := event.User()
	embed = embed.WithEmbedFooter(&discord.EmbedFooter{
		Text:    user.EffectiveName(),
		IconURL: user.EffectiveAvatarURL(),
	})

	return event.CreateMessage(noMentions(discord.NewMessageCreate().AddEmbeds(embed)))
}
