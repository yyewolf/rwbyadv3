package begin

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// welcomeBack is the text a successful veteran claim adds to the /begin
// reply: the greeting, the pack list and the set box's team.
func welcomeBack(c *veterans.Claimed) string {
	var box string
	if c.CardName != "" {
		box = fmt.Sprintf("Your %s's been waiting for you: here's a %s box.", c.CardName, c.SetID)
	} else {
		box = fmt.Sprintf("Here's a %s box.", c.SetID)
	}

	return utils.Joinln(
		"Welcome back, hunter. You played RWBY Adventures before: here's a 🎖️ Veteran badge and a pack to start again.",
		"Your pack :",
		fmt.Sprintf("- 1 special set box, %d rare boxes, %d classic boxes and %dⱠ.", veterans.PackRare, veterans.PackClassic, veterans.PackLiens),
		box,
	)
}

func (cmd *beginCommand) generator(player *models.Player, page int) (discord.Embed, discord.LayoutComponent) {
	embed := discord.NewEmbed()
	embed = embed.WithColor(cmd.deps.Config.App.BotColor)
	embed = embed.WithEmbedFooter(cmd.deps.Footer())

	// Pagination here
	maxPage := 2

	if page < 0 {
		page = maxPage
	}
	if page > maxPage {
		page = 0
	}

	embed = embed.WithTitlef("Welcome to RWBY Adventures (%d/%d)", page+1, maxPage+1)

	switch page {
	case 0:
		embed = cmd.pageOne(embed)
	case 1:
		embed = cmd.pageTwo(embed)
	case 2:
		embed = cmd.pageThree(embed)
	}

	customID := fmt.Sprintf("/begin/%s/%d", player.ID, page)

	return embed, discord.NewActionRow(
		discord.NewSecondaryButton("◀️ Prev", customID+"/"+componentActionPrev),
		discord.NewSecondaryButton("▶️ Next", customID+"/"+componentActionNext),
	)
}

func (cmd *beginCommand) pageOne(e discord.Embed) discord.Embed {
	e = e.AddField(
		"What is this?",
		utils.Joinln(
			"RWBY Adventures is a text-based adventure game set in the world of RWBY.",
			"Players can collect *cards*, battle each others in *duels*, take on dungeons, and more!",
			fmt.Sprintf("Using the %s command, you can always bring up a useful tooltip.", cmd.deps.CommandMention("help")),
		),
		false,
	)

	e = e.AddField(
		"Open-Source",
		utils.Joinln(
			"RWBY Adventures is also [open-source](https://github/yyewolf/rwbyadv3).",
			"A [documentation](https://yyewolf.github.io/rwbyadv3/main/) is also available for technical help and command insights.",
			"The documentation can be used to go further in-depth with the game mechanics.",
		),
		false,
	)

	// Disclaimer
	e = e.AddField(
		"Disclaimer",
		"*This is not endorsed by Rooster Teeth in any way. Views, opinions, and thoughts are all my own. Rooster Teeth and RWBY are trade names or registered trademarks of Rooster Teeth Productions, LLC. © Rooster Teeth Productions, LLC.*",
		false,
	)

	return e
}

func (cmd *beginCommand) pageTwo(e discord.Embed) discord.Embed {
	e = e.AddField(
		"Cards",
		utils.Joinln(
			"Not all of the characters from RWBY are implemented yet, but as time goes on, new cards will be added!",
			"Cards can also be grimms or other entities from the RWBY universe.",
		),
		false,
	)

	e = e.AddField(
		"Loot boxes",
		utils.Joinln(
			"Naturally, you can open loot boxes to obtain cards.",
			fmt.Sprintf("You can open a loot box using the %s command.", cmd.deps.CommandMention("open")),
			"You can even try it now!",
		),
		false,
	)

	return e
}

func (cmd *beginCommand) pageThree(e discord.Embed) discord.Embed {
	e = e.AddField(
		"Battles",
		utils.Joinln(
			"Players can battle each other in duels.",
			"Each player has a deck of cards, and they can use them to fight.",
			"Not all cards can be used in battles, this is to avoid issues with non-fighting characters.",
			"Zwei on the other hand, is combat ready!",
		),
		false,
	)

	e = e.AddField(
		"Trading",
		utils.Joinln(
			"Of course, players can trade cards with each other.",
			"There's even a marketplace where players can sell their cards to others.",
			"Also, in the marketplace, you can put cards up for auction!",
		),
		false,
	)

	e = e.AddField(
		"The end",
		utils.Joinln(
			"This does not represent all of the features, but rather a quick getting started!",
			"Feel free to explore the game and have fun!",
			"The support server is also available for any questions or feedback.",
		),
		false,
	)

	return e
}
