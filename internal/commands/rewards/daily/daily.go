package daily

import (
	"math/rand"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/loots"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/pkg/loottables"
	"github.com/yyewolf/rwbyadv3/pkg/loottables/item"
)

const (
	commandName        = "daily"
	commandDescription = "Get a daily reward for voting on Top.GG"
)

type dailyCommand struct {
	app interfaces.App
}

func DailyCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd dailyCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				app,
				cmd.HandleCommand,
				builder.WithPlayer(),
				builder.WithPlayerDaily(),
			))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *dailyCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)
	daily := currentPlayer.Daily
	if !daily.HasVoted {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithEmbeds(
					discord.NewEmbed().
						WithTitle("Daily Reward :").
						WithColor(cmd.app.Config().App.BotColor).
						WithDescriptionf("You did not vote yet, you can click [here](%s) to vote !", cmd.app.Config().TopGg.Url).
						WithEmbedFooter(cmd.app.Footer()),
				).
				WithEphemeral(true),
		)
	}

	var random = rand.New(rand.NewSource(rand.Int63()))

	// Create the loot table
	var lootTable = loottables.New(
		item.New(&loots.Liens{}, 10).
			OnlyDropOnce().
			WithAmountRange(100, 1500, 1).
			WithRepartitionFunc(
				item.RepartitionGaussian(int(120*(daily.Streak%7+1)), 50),
			),
		item.New(item.Nothing{}, 20),
	)

	list := lootTable.ChooseRandomItems(random, 5)

	texts := make([]string, 0)

	err := cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		// Give loots and create text
		for _, loot := range list {
			if loot, ok := loot.(loots.Loot); ok {
				if err := loot.PickedUp(event.Ctx, tx, currentPlayer); err != nil {
					return err
				}
				texts = append(texts, loot.RewardText(list))
			}
		}

		_, err := tx.Dailies.Where(ant.Eq(&models.Dailies.ID, daily.ID)).Update(event.Ctx, ant.Set(&models.Dailies.HasVoted, false))

		return err
	})
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitlef("Daily Reward : (%d 🔥)", daily.Streak).
					WithColor(cmd.app.Config().App.BotColor).
					WithDescription(
						utils.Joinln(
							"Thank you for your vote!",
							"Here's what you got :",
							"",
							utils.Joinln(texts...),
						),
					).
					WithEmbedFooter(cmd.app.Footer()),
			).
			WithEphemeral(true),
	)
}
