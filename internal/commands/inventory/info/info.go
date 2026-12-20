package info

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	buffcmd "github.com/yyewolf/rwbyadv3/internal/commands/inventory/buff"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	upgradecmd "github.com/yyewolf/rwbyadv3/internal/commands/inventory/upgrade"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/infocard"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "info"
	commandDescription = "Get information about a card in your inventory"

	bannerFile = "info.png"
)

type infoCommand struct {
	deps *deps.Deps
}

func InfoCommand(deps *deps.Deps) builder.Command {
	var cmd infoCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card",
					Description: "Which card do you want to see ? A number, or latest.",
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *infoCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}

	ref, err := cardref.Parse(event.SlashCommandInteractionData().String("card"))
	if err != nil {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("I did not understand the card number you sent...").
			WithEphemeral(true),
		)
	}

	var infoCard *models.Card

	switch {
	case ref.Empty(), ref.Number < 1:
		// No card given: show the selected card, as before.
		if currentPlayer.SelectedCard == nil {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("You need to select a card first, use `/select` command.").
				WithEphemeral(true),
			)
		}

		infoCard = currentPlayer.SelectedCard
	default:
		infoCard, err = cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, ref)
		if err != nil {
			if models.IsNotFound(err) {
				return event.CreateMessage(discord.NewMessageCreate().
					WithContent("Sorry, you do not have a card with this number...").
					WithEphemeral(true),
				)
			}
			return err
		}
	}

	// Drawing the banner takes a moment: answer first.
	if err := event.DeferCreateMessage(false); err != nil {
		return err
	}

	var banner bytes.Buffer
	if err := infocard.Render(&banner, cardBanner(infoCard)); err != nil {
		// Without the banner, everything it shows goes in an embed.
		slog.Error("could not draw a card banner", "err", err, "card_type", infoCard.CardType)
		files, embed, _ := infoCard.Message()
		_, err = event.UpdateInteractionResponse(discord.NewMessageUpdate().AddFiles(files).AddEmbeds(embed))
		return err
	}

	update := discord.NewMessageUpdate().AddFiles(discord.NewFile(bannerFile, "", &banner))

	// The Upgrade button launches the Activity's Forge on the card and the
	// Buff button opens the buff view; only the card's owner gets them.
	if infoCard.PlayerID == currentPlayer.ID {
		update = update.AddComponents(discord.NewActionRow(
			discord.NewPrimaryButton("Upgrade", upgradecmd.LaunchButtonID(infoCard.ID)),
			discord.NewPrimaryButton("Buff", buffcmd.ViewButtonID(infoCard.ID)),
		))
	}

	_, err = event.UpdateInteractionResponse(update)
	return err
}

// cardBanner is what the card banner shows.
func cardBanner(c *models.Card) infocard.Info {
	def := c.Primitive()
	stats := c.ComputedStats()

	info := infocard.Info{
		Name:     def.Name,
		Rarity:   c.Rarity,
		Grimm:    c.IsGrimm(),
		Level:    c.Level,
		XP:       c.ExperiencePoints,
		XPToNext: c.ExperiencePointsThreshold,
		Art:      infocard.ArtOf(c.CardType),
		Stats: []infocard.Tile{
			{Label: "Health", Value: infocard.Number(int64(stats.Health))},
			{Label: "Aura", Value: infocard.Number(int64(stats.Aura))},
			{Label: "Armor", Value: infocard.Number(int64(stats.Armor))},
			{Label: "Damage", Value: infocard.Number(int64(stats.Damage))},
		},
		Credits: def.CreditLines(),
	}

	// The fighting value, with the trained EV called out in the label
	// like the old embed did after the plain value.
	value := infocard.Tile{Label: "Value", Value: fmt.Sprintf("%.2f%%", c.EffectiveIV())}
	if c.EffortValue > 0 {
		value.Label += " · EV +" + models.FormatEV(c.EffortValue)
	}
	info.General = append(info.General, value)

	if len(def.Categories) > 0 {
		info.General = append(info.General, infocard.Tile{
			Label: "Category",
			Value: strings.Join(def.Categories, ", "),
			Small: true,
		})
	}

	if c.Buffs > 0 {
		info.General = append(info.General, infocard.Tile{
			Label: "Dust buffs",
			Value: "+" + infocard.Number(int64(c.Buffs)),
		})
	}

	return info
}
