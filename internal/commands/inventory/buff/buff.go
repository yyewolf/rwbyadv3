// Package buff is the /buff command and the Buff button /info puts on a
// card its owner views: it spends Dust crystals on permanent card buffs
// through internal/buffs, so chat and the Activity forge can never disagree
// about what a buff did.
package buff

import (
	"errors"
	"fmt"
	"strconv"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "buff"
	commandDescription = "Spend Dust crystals to buff a card"

	// buffCardViewId is the Buff button's route on /info: it opens the
	// buff view on the card.
	buffCardViewId = "/buff-card/{card_id}/view"

	// buffCardApplyId is the confirm button's route: it applies one buff
	// at the buff count the view was drawn at, so a stale view never pays
	// the wrong price.
	buffCardApplyId = "/buff-card/{card_id}/apply/{expected}"
)

// buffCardApplyFormat renders the confirm button's custom id for a card.
const buffCardApplyFormat = "/buff-card/%s/apply/%d"

// ViewButtonID is the custom id of the Buff button /info shows on a card its
// viewer owns: pressing it opens the buff view on the card.
func ViewButtonID(cardID uuid.UUID) string {
	return fmt.Sprintf("/buff-card/%s/view", cardID)
}

type buffCommand struct {
	deps *deps.Deps
}

// BuffCommand builds the /buff command.
func BuffCommand(deps *deps.Deps) builder.Command {
	var cmd buffCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to buff ? A number, or latest.",
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(buffCardViewId, cmd.HandleViewButton)
			r.ButtonComponent(buffCardApplyId, cmd.HandleApplyButton)
		},
	}
}

// HandleCommand shows the buff view of the card the player named.
func (cmd *buffCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	card, err := cardref.Find(event.Ctx, cmd.deps.DB, currentPlayer.ID, event.SlashCommandInteractionData().String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	return event.CreateMessage(viewMessage(card, currentPlayer.Dust))
}

// HandleViewButton is the Buff button /info puts on a card its viewer owns:
// it opens the buff view on the card.
func (cmd *buffCommand) HandleViewButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("This button no longer works."))
	}

	card, err := cmd.deps.DB.Cards.Find(event.Ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(ui.Ephemeral("This card is gone."))
		}
		return err
	}

	if ok, err := ui.OwnsMenu(event, card.PlayerID); !ok {
		return err
	}

	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	return event.CreateMessage(viewMessage(card, player.Dust))
}

// HandleApplyButton is the buff view's confirm button: it applies one buff,
// at the buff count the view was drawn at, and edits the message into what
// the buff did. Every refusal internal/buffs knows is its own ephemeral
// reply, nothing is charged on one.
func (cmd *buffCommand) HandleApplyButton(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	cardID, err := uuid.Parse(event.Vars["card_id"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("This button no longer works."))
	}
	expected, err := strconv.Atoi(event.Vars["expected"])
	if err != nil {
		return event.CreateMessage(ui.Ephemeral("This button no longer works."))
	}

	card, err := cmd.deps.DB.Cards.Find(event.Ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(ui.Ephemeral("This card is gone."))
		}
		return err
	}

	if ok, err := ui.OwnsMenu(event, card.PlayerID); !ok {
		return err
	}

	res, err := buffs.Apply(event.Ctx, cmd.deps.DB, event.User().ID.String(), cardID, expected)
	if err != nil {
		switch {
		case errors.Is(err, buffs.ErrCardUnavailable),
			errors.Is(err, buffs.ErrMaxBuffs),
			errors.Is(err, buffs.ErrStale),
			errors.Is(err, buffs.ErrNotEnoughDust):
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	return event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().
		AddEmbeds(resultEmbed(res)).
		// The view's buttons stay: the fresh row carries the new buff count,
		// so the next confirm cannot go stale.
		AddComponents(buffButton(res.Card, res.Dust))))
}

// viewMessage renders the buff view as a message the owner can confirm.
func viewMessage(card *models.Card, dust int64) discord.MessageCreate {
	embed, row := buffView(card, dust)
	return embedv2.Apply(discord.NewMessageCreate().AddEmbeds(embed).AddComponents(row))
}

// buffView renders the buff screen of a card and the viewer's Dust: the
// card's rarity with its plusses, the stats the next buff would raise (or
// the stats it settled at, once fully buffed), the viewer's Dust, and the
// confirm button, disabled with why when the card cannot be buffed.
func buffView(card *models.Card, dust int64) (discord.Embed, discord.LayoutComponent) {
	def := card.Primitive()
	before := card.ComputedStats()

	// A card at the cap has no next buff to promise: its stats show as
	// they are.
	stats := fmt.Sprintf("Health : %d\nDamage : %d\nAura : %d", before.Health, before.Damage, before.Aura)
	if _, ok := buffs.Cost(card.Buffs); ok {
		after := *card
		after.Buffs = card.Buffs + 1
		next := after.ComputedStats()
		stats = fmt.Sprintf("Health : %d → %d\n", before.Health, next.Health) +
			fmt.Sprintf("Damage : %d → %d\n", before.Damage, next.Damage) +
			fmt.Sprintf("Aura : %d → %d", before.Aura, next.Aura)
	}

	embed := discord.NewEmbed().
		WithTitle(def.Name).
		WithColor(card.RarityToColor()).
		AddFields(
			discord.EmbedField{
				Name:  "**Buff :**",
				Value: fmt.Sprintf("Rarity : %s\n", card.RarityString()),
			},
			discord.EmbedField{
				Name:  "**Stats :**",
				Value: stats,
			},
			discord.EmbedField{
				Name:  "**Dust :**",
				Value: fmt.Sprintf("You have **%d** ✨", dust),
			},
		)

	return embed, buffButton(card, dust)
}

// buffButton renders the confirm button: enabled with the price while the
// card can take another buff and the viewer can pay it, disabled with why
// otherwise. It carries the buff count the view was drawn at, so a view
// gone stale is caught before any Dust moves.
func buffButton(card *models.Card, dust int64) discord.LayoutComponent {
	price, ok := buffs.Cost(card.Buffs)

	label, disabled := "Fully buffed", true
	if ok {
		label, disabled = fmt.Sprintf("Buff (%d ✨)", price), dust < price
		if disabled {
			label = needMoreLabel(price - dust)
		}
	}

	button := discord.NewPrimaryButton(label, fmt.Sprintf(buffCardApplyFormat, card.ID, card.Buffs))
	if disabled {
		button = button.AsDisabled()
	}
	return discord.NewActionRow(button)
}

// needMoreLabel says how many Dust crystals short of the price the player
// is, singular when it is exactly one.
func needMoreLabel(missing int64) string {
	if missing == 1 {
		return "You need 1 more Dust crystal"
	}
	return fmt.Sprintf("You need %d more Dust crystals", missing)
}

// resultEmbed renders the card after the buff: the new rarity with its
// plusses, the new stats and the Dust left.
func resultEmbed(res *buffs.Result) discord.Embed {
	card := res.Card
	def := card.Primitive()
	stats := card.ComputedStats()

	return discord.NewEmbed().
		WithTitlef("%s is now %s", def.Name, card.RarityString()).
		WithColor(card.RarityToColor()).
		AddFields(
			discord.EmbedField{
				Name: "**Stats :**",
				Value: fmt.Sprintf("Health : %d\n", stats.Health) +
					fmt.Sprintf("Aura : %d\n", stats.Aura) +
					fmt.Sprintf("Armor : %d\n", stats.Armor) +
					fmt.Sprintf("Damage : %d", stats.Damage),
			},
			discord.EmbedField{
				Name:  "**Dust :**",
				Value: fmt.Sprintf("You have **%d** ✨ left.", res.Dust),
			},
		)
}
