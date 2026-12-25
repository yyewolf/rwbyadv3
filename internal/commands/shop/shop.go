package shop

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/shop"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "shop"
	commandDescription = "Spend your liens and Dust crystals"
)

// itemChoices are the /shop buy item choices, in the shop's order.
func itemChoices() []discord.ApplicationCommandOptionChoiceString {
	choices := make([]discord.ApplicationCommandOptionChoiceString, 0, len(shop.Items))
	for _, item := range shop.Items {
		choices = append(choices, discord.ApplicationCommandOptionChoiceString{Name: shop.Name(item), Value: string(item)})
	}
	return choices
}

// buyButtonID is a /shop view Buy button: who the view is for and the item.
const (
	buyButtonID     = "shop/buy/{player_id}/{item}"
	buyButtonFormat = "/shop/buy/%s/%s"
)

type shopCommand struct {
	deps *deps.Deps
}

func ShopCommand(deps *deps.Deps) builder.Command {
	var cmd shopCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Shop",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "view",
					Description: "See what the shop sells and what you can afford",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "buy",
					Description: "Buy an item",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "item",
							Description: "What do you want to buy ?",
							Required:    true,
							Choices:     itemChoices(),
						},
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How many (boost hours, packs or boxes) ?",
							MinValue:    new(1),
							MaxValue:    new(shop.MaxAmount),
						},
						discord.ApplicationCommandOptionString{
							Name:         "card",
							Description:  "Special box only: the card the box is for",
							Autocomplete: true,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/shop/view", cmd.View)
			r.Command("/shop/buy", cmd.Buy)
			r.Autocomplete("/shop/buy", cmd.AutocompleteCard)
			r.ButtonComponent("/"+buyButtonID, cmd.BuyButton)
		},
	}
}

func (cmd *shopCommand) View(event *handler.CommandEvent) error {
	embed, buttons, err := cmd.view(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	return ui.Reply(event, embed, buttons...)
}

// view is the shop's price list and the player's wallet, with a Buy button
// per item a single click can buy: the special box needs a card, so it is
// bought with /shop buy.
func (cmd *shopCommand) view(ctx context.Context, playerID string) (discord.Embed, []discord.LayoutComponent, error) {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(ctx, snowflake.MustParse(playerID), models.WithLootBoxes)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	embed := ui.Embed(cmd.deps, "Shop :").
		WithDescriptionf("Buy with the buttons, or several at once with %s.", cmd.deps.CommandMention("shop buy"))

	var boostLine string
	if currentPlayer.XPBoostActive(time.Now()) {
		boostLine = fmt.Sprintf("XP boost until <t:%d:t>", currentPlayer.XPBoostUntil.Unix())
	} else {
		boostLine = "XP boost : none"
	}

	counts := currentPlayer.LootBoxesCount()

	embed = embed.AddField(
		"Your wallet :",
		utils.Joinln(
			fmt.Sprintf("Liens : **%d**Ⱡ", currentPlayer.Liens),
			fmt.Sprintf("Dust : **%d** ✨", currentPlayer.Dust),
			boostLine,
			fmt.Sprintf("Boxes : **%d**/**%d** (%d classic, %d rare, %d special)",
				len(currentPlayer.Lootboxes), currentPlayer.BackpackLevel,
				counts[models.LootBoxClassic], counts[models.LootBoxRare], counts[models.LootBoxSpecial]),
		),
		false,
	)

	var lines []string
	var buttons []discord.ActionRowSubComponent
	for _, item := range shop.Items {
		lines = append(lines, shop.Name(item)+" : "+shop.PriceTag(item, currentPlayer.BackpackLevel))
		if item != shop.ItemSpecialBox {
			buttons = append(buttons, discord.NewSecondaryButton(buttonLabel(item), fmt.Sprintf(buyButtonFormat, currentPlayer.ID, item)))
		}
	}

	embed = embed.AddField("Items :", utils.Joinln(lines...), false)

	return embed, []discord.LayoutComponent{discord.NewActionRow(buttons...)}, nil
}

// buttonLabel is an item's Buy button label: Discord caps them at 80
// characters, and the price list already says what each item is.
func buttonLabel(item shop.Item) string {
	switch item {
	case shop.ItemXPBoost:
		return "XP boost"
	case shop.ItemBoxes:
		return "Classic boxes"
	case shop.ItemRareBoxes:
		return "Rare boxes"
	case shop.ItemBoxExchange:
		return "Exchange"
	case shop.ItemBackpack:
		return "Backpack"
	}
	return string(item)
}

// BuyButton buys one of an item from /shop view, then refreshes the view.
func (cmd *shopCommand) BuyButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	playerID := event.Vars["player_id"]
	if ok, err := ui.OwnsMenu(event, playerID); !ok {
		return err
	}

	item := shop.Item(event.Vars["item"])
	if !shop.Sells(item) || item == shop.ItemSpecialBox {
		return event.CreateMessage(ui.Ephemeral("This item is not in the shop..."))
	}

	receipt, err := shop.Purchase(event.Ctx, cmd.deps.DB, playerID, item, 1, "")
	if msg, ok := shop.Refusal(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	embed, buttons, err := cmd.view(event.Ctx, playerID)
	if err != nil {
		return err
	}
	if err := event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().WithEmbeds(embed).WithComponents(buttons...))); err != nil {
		return err
	}

	_, err = event.CreateFollowupMessage(ui.Ephemeral(receipt.Text()))
	return err
}

func (cmd *shopCommand) AutocompleteCard(event *handler.AutocompleteEvent) error {
	if focused := event.Data.Focused(); focused.Name != "card" {
		return event.Respond(
			discord.InteractionResponseTypeAutocompleteResult,
			discord.AutocompleteResult{Choices: []discord.AutocompleteChoice{}},
		)
	}

	query := strings.ToLower(event.Data.String("card"))

	type entry struct {
		id   string
		name string
	}

	var matches []entry
	for id, card := range cards.Cards {
		if strings.Contains(strings.ToLower(card.Name), query) {
			matches = append(matches, entry{id: id, name: card.Name})
		}
	}

	sort.Slice(matches, func(i, j int) bool { return matches[i].name < matches[j].name })

	if len(matches) > 25 {
		matches = matches[:25]
	}

	choices := make([]discord.AutocompleteChoice, 0, len(matches))
	for _, m := range matches {
		choices = append(choices, discord.AutocompleteChoiceString{Name: m.name, Value: m.id})
	}

	return event.Respond(
		discord.InteractionResponseTypeAutocompleteResult,
		discord.AutocompleteResult{Choices: choices},
	)
}

func (cmd *shopCommand) Buy(event *handler.CommandEvent) error {
	data := event.SlashCommandInteractionData()

	item := shop.Item(data.String("item"))
	cardTypeID := data.String("card")
	amount, msg := shop.CheckOrder(item, int64(data.Int("amount")), cardTypeID)
	if msg != "" {
		return event.CreateMessage(ui.Ephemeral(msg))
	}

	receipt, err := shop.Purchase(event.Ctx, cmd.deps.DB, event.User().ID.String(), item, amount, cardTypeID)
	if msg, ok := shop.Refusal(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral(receipt.Text()))
}
