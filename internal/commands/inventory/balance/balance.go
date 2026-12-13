package balance

import (
	"fmt"
	"reflect"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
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
	)

	if stars, ok := GoldStars(currentPlayer); ok {
		description = utils.Joinln(description, fmt.Sprintf("Gold stars : **%d**", stars))
	}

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

// GoldStars reports the player's gold stars when the Player model carries a
// GoldStars field: another branch adds it, and the balance shows it as soon
// as it lands. It reports false when the field is missing or nil.
func GoldStars(player *models.Player) (int64, bool) {
	if player == nil {
		return 0, false
	}

	field := reflect.Indirect(reflect.ValueOf(player)).FieldByName("GoldStars")
	if !field.IsValid() {
		return 0, false
	}

	switch field.Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		return field.Int(), true
	case reflect.Ptr:
		if field.IsNil() {
			return 0, false
		}
		if elem := field.Elem(); elem.Kind() == reflect.Int64 || elem.Kind() == reflect.Int {
			return elem.Int(), true
		}
	}

	return 0, false
}
