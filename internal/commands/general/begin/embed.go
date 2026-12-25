package begin

import (
	"fmt"
	"net/url"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// welcomeBack is the text a successful veteran claim adds to the /begin
// reply: the greeting, the pack list and the set box's team. The wording
// lives in the veterans package so the periodic job's DM shows the same.
func welcomeBack(c *veterans.Claimed) string {
	return veterans.WelcomeBack(c)
}

// disclaimer is the fan game notice every welcome carries.
const disclaimer = "*RWBY Adventures is a fan game, not endorsed by Rooster Teeth. Rooster Teeth and RWBY are trade names or registered trademarks of Rooster Teeth Productions, LLC. © Rooster Teeth Productions, LLC.*"

// welcome is the /begin reply: what the player starts with and the first
// three things to do, the first of which the Open button does for them.
func (cmd *beginCommand) welcome(player *models.Player) discord.Embed {
	return discord.NewEmbed().
		WithColor(cmd.deps.Config.App.BotColor).
		WithEmbedFooter(cmd.deps.Footer()).
		WithTitle("Welcome to RWBY Adventures").
		WithDescription(utils.Joinln(
			fmt.Sprintf("Your account is ready: **%dⱠ** and a classic box to open.", player.Liens),
			"",
			"**1.** Open the box. Your first card becomes your fighter.",
			"**2.** Try a practice run: arena and dungeon practice are free.",
			"**3.** Run a dungeon or fight a Grimm for liens, XP and boxes.",
			"",
			fmt.Sprintf("To open the game later, use %s. %s lists every command.",
				cmd.deps.CommandMention("play"), cmd.deps.CommandMention("help")),
			"",
			disclaimer,
		))
}

// buttons is the welcome's row: Open your box, and the guide on the site
// when the bot knows its own address.
func (cmd *beginCommand) buttons() discord.LayoutComponent {
	row := []discord.ActionRowSubComponent{discord.NewPrimaryButton("Open your box", openButtonID)}
	if guide := guideURL(cmd.deps.Config.App.BaseURI); guide != "" {
		row = append(row, discord.NewLinkButton("Guide", guide))
	}
	return discord.NewActionRow(row...)
}

// guideURL is the site's getting started page, or "" without a base: a
// link button needs an absolute URL.
func guideURL(base string) string {
	if base == "" {
		return ""
	}
	u, err := url.JoinPath(base, "/docs/start/")
	if err != nil {
		return ""
	}
	return u
}
