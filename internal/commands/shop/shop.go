package shop

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "shop"
	commandDescription = "Spend your liens and gold stars"
)

const maxAmount = 100

var itemChoices = []discord.ApplicationCommandOptionChoiceString{
	{Name: "XP boost (1 hour)", Value: string(ItemXPBoost)},
	{Name: "Classic boxes (x2)", Value: string(ItemBoxes)},
	{Name: "Classic Grimm boxes (x2)", Value: string(ItemGrimmBoxes)},
	{Name: "Rare boxes (x3)", Value: string(ItemRareBoxes)},
	{Name: "Rare Grimm box", Value: string(ItemRareGrimmBox)},
	{Name: "Box exchange (10 classic for 1 rare)", Value: string(ItemBoxExchange)},
	{Name: "Backpack extension", Value: string(ItemBackpack)},
	{Name: "Special box", Value: string(ItemSpecialBox)},
}

var (
	errNotEnoughLiens = errors.New("not enough liens")
	errNotEnoughStars = errors.New("not enough gold stars")
	errBackpackFull   = errors.New("not enough box slots")
	errNotEnoughBoxes = errors.New("not enough classic boxes")
	errUnknownCard    = errors.New("unknown card")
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
							Choices:     itemChoices,
						},
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How many (boost hours, packs or boxes) ?",
							MinValue:    new(1),
							MaxValue:    new(maxAmount),
						},
						discord.ApplicationCommandOptionString{
							Name:         "card",
							Description:  "For special_box: the card the box should be for",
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
		},
	}
}

func (cmd *shopCommand) View(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes)
	if err != nil {
		return err
	}

	embed := cmd.generator(currentPlayer)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().AddEmbeds(embed),
	)
}

func (cmd *shopCommand) generator(currentPlayer *models.Player) discord.Embed {
	embed := discord.NewEmbed().
		WithTitle("Shop :").
		WithDescriptionf("To buy an item, use %s.", cmd.deps.CommandMention("shop buy")).
		WithColor(cmd.deps.Config.App.BotColor)

	counts := currentPlayer.LootBoxesCount()

	var boostLine string
	if currentPlayer.XPBoostActive(time.Now()) {
		boostLine = fmt.Sprintf("XP boost until <t:%d:t>", currentPlayer.XPBoostUntil.Unix())
	} else {
		boostLine = "XP boost : none"
	}

	embed = embed.AddField(
		"Your wallet :",
		utils.Joinln(
			fmt.Sprintf("Liens : **%d**Ⱡ", currentPlayer.Liens),
			fmt.Sprintf("Gold stars : **%d**", currentPlayer.GoldStars),
			fmt.Sprintf("Boxes : **%d**/**%d**", len(currentPlayer.Lootboxes), currentPlayer.BackpackLevel),
			boostLine,
		),
		true,
	)

	backpackPrice, _ := Price(ItemBackpack, 1, currentPlayer.BackpackLevel)

	embed = embed.AddField(
		"Items :",
		utils.Joinln(
			fmt.Sprintf("XP boost (1 hour) : **%d**Ⱡ", XPBoostPricePerHour),
			fmt.Sprintf("Classic boxes (x2) : **%d**Ⱡ", BoxesPackPrice),
			fmt.Sprintf("Classic Grimm boxes (x2) : **%d**Ⱡ", BoxesPackPrice),
			fmt.Sprintf("Rare boxes (x3) : **%d**Ⱡ", RareBoxesPackPrice),
			fmt.Sprintf("Rare Grimm box : **%d** gold stars", SpecialBoxPrice),
			fmt.Sprintf("Box exchange : 10 classic boxes for 1 rare box"),
			fmt.Sprintf("Backpack extension (+1 box slot) : **%d**Ⱡ", backpackPrice),
			fmt.Sprintf("Special box : **%d** gold stars", SpecialBoxPrice),
		),
		true,
	)

	embed = embed.AddField(
		"Your boxes :",
		utils.Joinln(
			fmt.Sprintf("Classic boxes : **%d**", counts[models.LootBoxClassic]),
			fmt.Sprintf("Classic Grimm boxes : **%d**", counts[models.LootBoxClassicGrimm]),
			fmt.Sprintf("Rare boxes : **%d**", counts[models.LootBoxRare]),
			fmt.Sprintf("Rare Grimm boxes : **%d**", counts[models.LootBoxRareGrimm]),
			fmt.Sprintf("Special boxes : **%d**", counts[models.LootBoxSpecial]),
		),
		true,
	)

	return embed.WithEmbedFooter(cmd.deps.Footer())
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

	item := Item(data.String("item"))
	if !isItem(item) {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("This item is not in the shop...").
			WithEphemeral(true),
		)
	}

	amount := int64(data.Int("amount"))
	if item != ItemBackpack {
		if amount == 0 {
			amount = 1
		}
		if amount < 1 || amount > maxAmount {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContentf("The amount must be between 1 and %d...", maxAmount).
				WithEphemeral(true),
			)
		}
	}

	cardTypeID := data.String("card")
	if item == ItemSpecialBox && cardTypeID != "" && cards.Cards[cardTypeID] == nil {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("I don't know this card...").
			WithEphemeral(true),
		)
	}

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	text, err := cmd.purchase(event, currentPlayer, item, amount, cardTypeID)
	if err != nil {
		switch {
		case errors.Is(err, errNotEnoughLiens):
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You don't have enough liens...").
				WithEphemeral(true),
			)
		case errors.Is(err, errNotEnoughStars):
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You don't have enough gold stars...").
				WithEphemeral(true),
			)
		case errors.Is(err, errBackpackFull):
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You already have too many loot boxes...").
				WithEphemeral(true),
			)
		case errors.Is(err, errNotEnoughBoxes):
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You don't have enough classic boxes...").
				WithEphemeral(true),
			)
		}
		return err
	}

	return event.CreateMessage(discord.NewMessageCreate().
		WithContent(text).
		WithEphemeral(true),
	)
}

func isItem(item Item) bool {
	for _, known := range Items {
		if item == known {
			return true
		}
	}
	return false
}

// purchase runs the whole purchase in one transaction: the player's row is
// locked, the price is recomputed from it, and the balance only moves with a
// conditional update, so balances can't go negative under concurrency.
func (cmd *shopCommand) purchase(event *handler.CommandEvent, player *models.Player, item Item, amount int64, cardTypeID string) (string, error) {
	playerID := player.ID
	now := time.Now()

	var text string

	err := cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// Hold the player's row so concurrent purchases cannot race on the
		// balances, the slots and the boost end.
		p, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			Single(event.Ctx)
		if err != nil {
			return err
		}

		price, err := Price(item, amount, p.BackpackLevel)
		if err != nil {
			return err
		}

		// Pay with a conditional update: 0 rows affected means the balance
		// was too low.
		if price > 0 {
			if err := pay(tx, event.Ctx, p.ID, item, price); err != nil {
				return err
			}
		}

		switch item {
		case ItemXPBoost:
			end := BoostEnd(derefTime(p.XPBoostUntil), p.XPBoostActive(now), now, amount)
			if _, err := tx.Players.
				Where(ant.Eq(&models.Players.ID, p.ID)).
				Update(event.Ctx, ant.Set(&models.Players.XPBoostUntil, &end)); err != nil {
				return err
			}
			text = fmt.Sprintf("Your XP boost lasts until <t:%d:t> !", end.Unix())

		case ItemBoxes, ItemGrimmBoxes, ItemRareBoxes, ItemRareGrimmBox, ItemSpecialBox:
			boxCount, err := tx.LootBoxes.
				Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).
				Count(event.Ctx)
			if err != nil {
				return err
			}

			gained := BoxesGained(item) * amount
			if !BoxesFit(boxCount, gained, p.BackpackLevel) {
				return errBackpackFull
			}

			boxType, boxTypeError := BoxTypeOf(item)
			if boxTypeError != nil {
				return boxTypeError
			}

			boxes := make([]*models.LootBox, 0, gained)
			for range gained {
				box := &models.LootBox{PlayerID: p.ID, Type: boxType}
				if boxType == models.LootBoxSpecial && cardTypeID != "" {
					id := cardTypeID
					box.CardTypeID = &id
				}
				boxes = append(boxes, box)
			}

			if err := tx.LootBoxes.Insert(event.Ctx, boxes...); err != nil {
				return err
			}

			if boxType == models.LootBoxSpecial && cardTypeID != "" {
				text = fmt.Sprintf("You bought %d special %s for **%s** !", amount, boxesWord(amount), cards.Cards[cardTypeID].Name)
			} else {
				text = fmt.Sprintf("You bought %d %s %s !", gained, boxType.Label(), boxesWord(gained))
			}

		case ItemBoxExchange:
			need := ExchangeNeed(amount)
			classics, err := tx.LootBoxes.
				Where(
					ant.Eq(&models.LootBoxes.PlayerID, p.ID),
					ant.Eq(&models.LootBoxes.Type, models.LootBoxClassic),
				).
				OrderBy(&models.LootBoxes.CreatedAt).
				All(event.Ctx)
			if err != nil {
				return err
			}
			if int64(len(classics)) < need {
				return errNotEnoughBoxes
			}

			ids := make([]uuid.UUID, 0, need)
			for _, box := range classics[:need] {
				ids = append(ids, box.ID)
			}

			deleted, err := tx.LootBoxes.
				Where(ant.In(&models.LootBoxes.ID, ids...)).
				Delete(event.Ctx)
			if err != nil {
				return err
			}
			if deleted < need {
				// A concurrent open took one of the boxes: undo everything.
				return errNotEnoughBoxes
			}

			boxes := make([]*models.LootBox, 0, amount)
			for range amount {
				boxes = append(boxes, &models.LootBox{PlayerID: p.ID, Type: models.LootBoxRare})
			}
			if err := tx.LootBoxes.Insert(event.Ctx, boxes...); err != nil {
				return err
			}

			text = fmt.Sprintf("You exchanged %d classic %s for %d rare %s !", need, boxesWord(need), amount, boxesWord(amount))

		case ItemBackpack:
			if _, err := tx.Players.
				Where(ant.Eq(&models.Players.ID, p.ID)).
				Update(event.Ctx, ant.Inc(&models.Players.BackpackLevel, 1)); err != nil {
				return err
			}
			text = "You bought a backpack extension !"
		}

		return nil
	})

	return text, err
}

// pay moves the price out of the player's balance with a conditional update:
// it only affects the row when the balance covers the price.
func pay(tx *models.DB, ctx context.Context, playerID string, item Item, price int64) error {
	switch CurrencyOf(item) {
	case CurrencyLiens:
		n, err := tx.Players.
			Where(
				ant.Eq(&models.Players.ID, playerID),
				ant.Gte(&models.Players.Liens, price),
			).
			Update(ctx, ant.Dec(&models.Players.Liens, price))
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotEnoughLiens
		}
	case CurrencyGoldStars:
		n, err := tx.Players.
			Where(
				ant.Eq(&models.Players.ID, playerID),
				ant.Gte(&models.Players.GoldStars, price),
			).
			Update(ctx, ant.Dec(&models.Players.GoldStars, price))
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotEnoughStars
		}
	}

	return nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func boxesWord(n int64) string {
	if n == 1 {
		return "box"
	}
	return "boxes"
}
