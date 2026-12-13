package compare

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "compare"
	commandDescription = "Compare two of your cards side by side"
)

type compareCommand struct {
	deps *deps.Deps
}

func CompareCommand(deps *deps.Deps) builder.Command {
	var cmd compareCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "card1",
					Description: "The first card: a number, or latest.",
					Required:    true,
				},
				discord.ApplicationCommandOptionString{
					Name:        "card2",
					Description: "The second card: a number, or latest.",
					Required:    true,
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *compareCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	data := event.SlashCommandInteractionData()

	firstRef, err := cardref.Parse(data.String("card1"))
	if err != nil || firstRef.Empty() || firstRef.Number < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please give the number of the first card to compare...").
			WithEphemeral(true),
		)
	}

	secondRef, err := cardref.Parse(data.String("card2"))
	if err != nil || secondRef.Empty() || secondRef.Number < 1 {
		return event.CreateMessage(discord.NewMessageCreate().
			WithContent("Please give the number of the second card to compare...").
			WithEphemeral(true),
		)
	}

	first, err := cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, firstRef)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a card with this number...").
				WithEphemeral(true),
			)
		}
		return err
	}

	second, err := cardref.Resolve(event.Ctx, cmd.deps.DB, currentPlayer.ID, secondRef)
	if err != nil {
		if models.IsNotFound(err) {
			return event.CreateMessage(discord.NewMessageCreate().
				WithContent("Sorry, you do not have a card with this number...").
				WithEphemeral(true),
			)
		}
		return err
	}

	color := first.RarityToColor()
	if second.RarityToColor() > color {
		color = second.RarityToColor()
	}

	embed := discord.NewEmbed().
		WithTitle("Comparing your cards :").
		WithColor(color).
		AddFields(
			discord.EmbedField{
				Name:  cardrefName(firstRef),
				Value: side(first, second),
			},
			discord.EmbedField{
				Name:  cardrefName(secondRef),
				Value: side(second, first),
			},
		).
		WithEmbedFooter(cmd.deps.Footer())

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().AddEmbeds(embed),
	)
}

// cardrefName is how a compared card is titled: the reference the player
// gave, so both sides stay tellable apart.
func cardrefName(ref cardref.Ref) string {
	if ref.Latest {
		return "latest"
	}

	return fmt.Sprintf("N°%d", ref.Number)
}

// side renders one card of the comparison: the better value of each line is
// bolded, the other card is there for the comparison.
func side(card *models.Card, other *models.Card) string {
	stats := card.ComputedStats()
	otherStats := other.ComputedStats()

	name := ""
	if card.Type != nil {
		name = card.Type.Name
	}

	rarity := card.RarityString()
	if card.Rarity > other.Rarity {
		rarity = "**" + rarity + "**"
	}

	return utils.Joinln(
		fmt.Sprintf("Name : %s", name),
		fmt.Sprintf("Rarity : %s", rarity),
		fmt.Sprintf("Level : %s", marked(card.Level, other.Level, "%d")),
		fmt.Sprintf("Value : %s", marked(card.IndividualValue, other.IndividualValue, "%.2f%%")),
		fmt.Sprintf("Buffs : %s", marked(int64(card.Buffs), int64(other.Buffs), "%d")),
		fmt.Sprintf("Health : %s", marked(int64(stats.Health), int64(otherStats.Health), "%d")),
		fmt.Sprintf("Aura : %s", marked(int64(stats.Aura), int64(otherStats.Aura), "%d")),
		fmt.Sprintf("Armor : %s", marked(int64(stats.Armor), int64(otherStats.Armor), "%d")),
		fmt.Sprintf("Damage : %s", marked(int64(stats.Damage), int64(otherStats.Damage), "%d")),
	)
}

// marked formats one value of the comparison and bolds it when it beats the
// other side. A tie leaves both plain.
func marked[T int64 | float64](a, b T, format string) string {
	value := fmt.Sprintf(format, a)
	if a > b {
		return "**" + value + "**"
	}

	return value
}
