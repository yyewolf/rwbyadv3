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
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "shop"
	commandDescription = "Spend your liens and Dust crystals"
)

const MaxAmount = 100

// itemChoices are the /shop buy item choices, in the shop's order.
func itemChoices() []discord.ApplicationCommandOptionChoiceString {
	choices := make([]discord.ApplicationCommandOptionChoiceString, 0, len(Items))
	for _, item := range Items {
		choices = append(choices, discord.ApplicationCommandOptionChoiceString{Name: Name(item), Value: string(item)})
	}
	return choices
}

// buyButtonID is a /shop view Buy button: who the view is for and the item.
const (
	buyButtonID     = "shop/buy/{player_id}/{item}"
	buyButtonFormat = "/shop/buy/%s/%s"
)

// refusals are what the player is told when a purchase is refused.
var refusals = []struct {
	err error
	msg string
}{
	{errNotEnoughLiens, "You don't have enough liens..."},
	{errNotEnoughDust, "You don't have enough Dust crystals..."},
	{errBackpackFull, "You already have too many loot boxes: open some, or buy a backpack extension."},
	{errNotEnoughBoxes, "You don't have enough classic boxes..."},
}

// Refusal is what to tell the player when err refused the purchase.
func Refusal(err error) (string, bool) {
	for _, r := range refusals {
		if errors.Is(err, r.err) {
			return r.msg, true
		}
	}
	return "", false
}

var (
	errNotEnoughLiens = errors.New("not enough liens")
	errNotEnoughDust  = errors.New("not enough dust")
	errBackpackFull   = errors.New("not enough box slots")
	errNotEnoughBoxes = errors.New("not enough classic boxes")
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
							MaxValue:    new(MaxAmount),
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
	var buttons []discord.InteractiveComponent
	for _, item := range Items {
		lines = append(lines, Name(item)+" : "+PriceTag(item, currentPlayer.BackpackLevel))
		if item != ItemSpecialBox {
			buttons = append(buttons, discord.NewSecondaryButton(buttonLabel(item), fmt.Sprintf(buyButtonFormat, currentPlayer.ID, item)))
		}
	}

	embed = embed.AddField("Items :", utils.Joinln(lines...), false)

	return embed, []discord.LayoutComponent{discord.NewActionRow(buttons...)}, nil
}

// buttonLabel is an item's Buy button label: Discord caps them at 80
// characters, and the price list already says what each item is.
func buttonLabel(item Item) string {
	switch item {
	case ItemXPBoost:
		return "XP boost"
	case ItemBoxes:
		return "Classic boxes"
	case ItemRareBoxes:
		return "Rare boxes"
	case ItemBoxExchange:
		return "Exchange"
	case ItemBackpack:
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

	item := Item(event.Vars["item"])
	if !isItem(item) || item == ItemSpecialBox {
		return event.CreateMessage(ui.Ephemeral("This item is not in the shop..."))
	}

	receipt, err := Purchase(event.Ctx, cmd.deps.DB, playerID, item, 1, "")
	if msg, ok := Refusal(err); ok {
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

	item := Item(data.String("item"))
	cardTypeID := data.String("card")
	amount, msg := CheckOrder(item, int64(data.Int("amount")), cardTypeID)
	if msg != "" {
		return event.CreateMessage(ui.Ephemeral(msg))
	}

	receipt, err := Purchase(event.Ctx, cmd.deps.DB, event.User().ID.String(), item, amount, cardTypeID)
	if msg, ok := Refusal(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral(receipt.Text()))
}

func isItem(item Item) bool {
	for _, known := range Items {
		if item == known {
			return true
		}
	}
	return false
}

// Receipt is what a purchase did, for the bot and the Activity to word.
type Receipt struct {
	Item Item
	// Amount is the amount bought: hours, packs, boxes or exchanges.
	Amount int64
	// BoostEnd is when the XP boost now ends, for an XP boost.
	BoostEnd time.Time
	// Gained is how many boxes the purchase added, of BoxType.
	Gained  int64
	BoxType models.LootBoxType
	// CardTypeID is the card a special box is for, "" for any card.
	CardTypeID string
	// Exchanged is how many classic boxes an exchange took.
	Exchanged int64
}

// Text is the receipt as the bot says it, with Discord markdown.
func (r Receipt) Text() string {
	switch r.Item {
	case ItemXPBoost:
		return fmt.Sprintf("Your XP boost lasts until <t:%d:t> !", r.BoostEnd.Unix())
	case ItemBoxes, ItemRareBoxes, ItemSpecialBox:
		if r.BoxType == models.LootBoxSpecial && r.CardTypeID != "" {
			return fmt.Sprintf("You bought %d special %s for **%s** !", r.Amount, boxesWord(r.Amount), cards.Cards[r.CardTypeID].Name)
		}
		return fmt.Sprintf("You bought %d %s %s !", r.Gained, r.BoxType.Label(), boxesWord(r.Gained))
	case ItemBoxExchange:
		return fmt.Sprintf("You exchanged %d classic %s for %d rare %s !", r.Exchanged, boxesWord(r.Exchanged), r.Amount, boxesWord(r.Amount))
	case ItemBackpack:
		return "You bought a backpack extension !"
	}
	return ""
}

// Plain is the receipt without markdown, for the Activity. The XP boost's
// end is left out: the Activity shows it in its wallet, in local time.
func (r Receipt) Plain() string {
	switch r.Item {
	case ItemXPBoost:
		return fmt.Sprintf("XP boost extended by %d %s.", r.Amount, plural(r.Amount, "hour", "hours"))
	case ItemBoxes, ItemRareBoxes, ItemSpecialBox:
		if r.BoxType == models.LootBoxSpecial && r.CardTypeID != "" {
			return fmt.Sprintf("You bought %d special %s for %s.", r.Amount, boxesWord(r.Amount), cards.Cards[r.CardTypeID].Name)
		}
		return fmt.Sprintf("You bought %d %s %s.", r.Gained, r.BoxType.Label(), boxesWord(r.Gained))
	case ItemBoxExchange:
		return fmt.Sprintf("You exchanged %d classic %s for %d rare %s.", r.Exchanged, boxesWord(r.Exchanged), r.Amount, boxesWord(r.Amount))
	case ItemBackpack:
		return "You bought a backpack extension."
	}
	return ""
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// CheckOrder validates a purchase before Purchase runs it: the item, the
// amount (0 means 1; the backpack ignores it) and the special box's card.
// It returns the amount to buy, or the sentence that refuses the order.
func CheckOrder(item Item, amount int64, cardTypeID string) (int64, string) {
	if !isItem(item) {
		return 0, "This item is not in the shop..."
	}
	if item != ItemBackpack {
		if amount == 0 {
			amount = 1
		}
		if amount < 1 || amount > MaxAmount {
			return 0, fmt.Sprintf("The amount must be between 1 and %d...", MaxAmount)
		}
	}
	if cardTypeID != "" && (item != ItemSpecialBox || cards.Cards[cardTypeID] == nil) {
		return 0, "I don't know this card..."
	}
	return amount, ""
}

// Purchase runs the whole purchase in one transaction: the player's row is
// locked, the price is recomputed from it, and the balance only moves with a
// conditional update, so balances can't go negative under concurrency.
// Run CheckOrder first; Refusal words the errors a player can cause.
func Purchase(ctx context.Context, db *models.DB, playerID string, item Item, amount int64, cardTypeID string) (Receipt, error) {
	now := time.Now()

	r := Receipt{Item: item, Amount: amount, CardTypeID: cardTypeID}

	err := db.Tx(ctx, func(tx *models.DB) error {
		// Hold the player's row so concurrent purchases cannot race on the
		// balances, the slots and the boost end.
		p, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			Single(ctx)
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
			if err := pay(tx, ctx, p.ID, item, price); err != nil {
				return err
			}
		}

		switch item {
		case ItemXPBoost:
			end := BoostEnd(derefTime(p.XPBoostUntil), p.XPBoostActive(now), now, amount)
			if _, err := tx.Players.
				Where(ant.Eq(&models.Players.ID, p.ID)).
				Update(ctx, ant.Set(&models.Players.XPBoostUntil, &end)); err != nil {
				return err
			}
			r.BoostEnd = end

		case ItemBoxes, ItemRareBoxes, ItemSpecialBox:
			boxCount, err := tx.LootBoxes.
				Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).
				Count(ctx)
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

			if err := tx.LootBoxes.Insert(ctx, boxes...); err != nil {
				return err
			}
			if err := recordBoxesGiven(ctx, tx, p.ID, ledger.SourceShop, boxes); err != nil {
				return err
			}

			r.Gained, r.BoxType = gained, boxType

		case ItemBoxExchange:
			need := ExchangeNeed(amount)
			classics, err := tx.LootBoxes.
				Where(
					ant.Eq(&models.LootBoxes.PlayerID, p.ID),
					ant.Eq(&models.LootBoxes.Type, models.LootBoxClassic),
				).
				OrderBy(&models.LootBoxes.CreatedAt).
				All(ctx)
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
				Delete(ctx)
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
			if err := tx.LootBoxes.Insert(ctx, boxes...); err != nil {
				return err
			}
			if err := recordBoxesGiven(ctx, tx, p.ID, ledger.SourceShop, boxes); err != nil {
				return err
			}

			r.Exchanged = need

		case ItemBackpack:
			if _, err := tx.Players.
				Where(ant.Eq(&models.Players.ID, p.ID)).
				Update(ctx, ant.Inc(&models.Players.BackpackLevel, 1)); err != nil {
				return err
			}
		}

		return nil
	})

	return r, err
}

// recordBoxesGiven writes one box.given event per box the shop just
// granted, in the same transaction as their insert.
func recordBoxesGiven(ctx context.Context, tx *models.DB, playerID string, src ledger.Source, boxes []*models.LootBox) error {
	evs := make([]ledger.Event, 0, len(boxes))
	for _, b := range boxes {
		data := map[string]any{"box": string(b.Type)}
		if b.CardTypeID != nil {
			data["card"] = *b.CardTypeID
		}
		evs = append(evs, ledger.Event{
			Kind:     ledger.KindBoxGiven,
			Source:   src,
			PlayerID: playerID,
			Data:     data,
		})
	}
	return ledger.Record(ctx, tx, evs...)
}

// pay moves the price out of the player's balance through the ledger's
// conditional spend: it only affects the row when the balance covers the
// price, and records the change when it does.
func pay(tx *models.DB, ctx context.Context, playerID string, item Item, price int64) error {
	switch CurrencyOf(item) {
	case CurrencyLiens:
		ok, err := ledger.SpendLiens(ctx, tx, playerID, price, ledger.SourceShop)
		if err != nil {
			return err
		}
		if !ok {
			return errNotEnoughLiens
		}
	case CurrencyDust:
		ok, err := ledger.SpendDust(ctx, tx, playerID, price, ledger.SourceShop)
		if err != nil {
			return err
		}
		if !ok {
			return errNotEnoughDust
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
