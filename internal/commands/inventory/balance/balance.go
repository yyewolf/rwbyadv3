package balance

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "balance"
	commandDescription = "Check out your balance"
)

type balanceCommand struct {
	deps *deps.Deps
}

func BalanceCommand(deps *deps.Deps) builder.Command {
	var cmd balanceCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Inventory",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *balanceCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	username := event.User().Username
	if event.User().GlobalName != nil {
		username = *event.User().GlobalName
	}

	description := utils.Joinln(
		fmt.Sprintf("Liens : **%d**Ⱡ", currentPlayer.Liens),
		fmt.Sprintf("Locked in auctions : **%d**Ⱡ", currentPlayer.LiensInAuction),
		fmt.Sprintf("Gold stars : **%d**", currentPlayer.GoldStars),
	)

	embed := discord.NewEmbed().
		WithTitlef("%s's balance :", username).
		WithDescription(description).
		WithColor(cmd.deps.Config.App.BotColor).
		WithEmbedFooter(cmd.deps.Footer())

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().AddEmbeds(embed),
	)
}
