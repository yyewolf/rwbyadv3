package inventory

import (
	"context"
	"fmt"
	"math"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

var (
	perPage = 10.0
)

func (cmd *inventoryCommand) generator(username string, currentPlayer *models.Player, page int) (discord.Embed, discord.LayoutComponent, error) {
	embed := discord.NewEmbed()
	embed = embed.WithTitlef("%s's inventory :", username)
	embed = embed.WithDescriptionf("To select a character, please use %s.", cmd.app.CommandMention("select"))
	embed = embed.WithColor(cmd.app.Config().App.BotColor)
	embed = embed.WithEmbedFooter(cmd.app.Footer())

	// Pagination here
	available := cmd.app.Db().PlayerCards(currentPlayer.ID).
		Where(ant.Eq(&models.Cards.Available, true))

	n, err := available.Count(context.Background())
	if err != nil {
		return discord.Embed{}, nil, err
	}

	count := int(n)

	total := count
	maxPage := int(math.Ceil(float64(total)/perPage)) - 1

	var field discord.EmbedField

	if page < 0 {
		page = maxPage
	}
	if page > maxPage {
		page = 0
	}

	top := (page + 1) * int(perPage)
	if top > count {
		top = count
	}

	cards, err := available.
		Offset(page * int(perPage)).
		Limit(int(perPage)).
		All(context.Background())
	if err != nil {
		return discord.Embed{}, nil, err
	}

	field.Name = fmt.Sprintf("Cards (page %d/%d) :", page+1, maxPage+1)

	for i, card := range cards {
		idx := page*int(perPage) + i + 1
		field.Value += fmt.Sprintf("`N°%d | %s`\n", idx, card.FullString())
	}

	if len(cards) == 0 {
		field.Name = "Cards :"
		field.Value = "You have no cards to be shown."
	}

	embed = embed.AddFields(field)

	customID := fmt.Sprintf("/inventory/%s/%d", currentPlayer.ID, page)

	return embed, discord.NewActionRow(
		discord.NewSecondaryButton("◀️ Prev", customID+"/"+componentActionPrev),
		discord.NewSecondaryButton("🔄 Refresh", customID+"/"+componentActionRefresh),
		discord.NewSecondaryButton("▶️ Next", customID+"/"+componentActionNext),
	), nil
}
