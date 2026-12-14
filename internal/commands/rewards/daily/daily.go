package daily

import (
	"math/rand"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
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
	deps *deps.Deps
}

func DailyCommand(deps *deps.Deps) builder.Command {
	var cmd dailyCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Rewards",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
	}
}

func (cmd *dailyCommand) HandleCommand(event *handler.CommandEvent) error {
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	daily, err := cmd.deps.DB.GetOrCreateDaily(event.Ctx, player.ID)
	if err != nil {
		return err
	}

	if !daily.HasVoted {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithEmbeds(
					discord.NewEmbed().
						WithTitle("Daily Reward :").
						WithColor(cmd.deps.Config.App.BotColor).
						WithDescriptionf("You did not vote yet, you can click [here](%s) to vote !", cmd.deps.Config.VoteURL()).
						WithEmbedFooter(cmd.deps.Footer()),
				).
				WithEphemeral(true),
		)
	}

	list := dailyLoot(rand.New(rand.NewSource(rand.Int63())), daily.Streak)

	texts := make([]string, 0)

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// Give loots and create text
		for _, loot := range list {
			if loot, ok := loot.(loots.Loot); ok {
				if err := loot.PickedUp(event.Ctx, tx, player); err != nil {
					return err
				}
				texts = append(texts, loot.RewardText(list))
			}
		}

		_, err := tx.Dailies.Where(ant.Eq(&models.Dailies.ID, daily.ID)).Update(event.Ctx, ant.Set(&models.Dailies.HasVoted, false))

		return err
	})
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitlef("Daily Reward : (%d 🔥)", daily.Streak).
					WithColor(cmd.deps.Config.App.BotColor).
					WithDescription(
						utils.Joinln(
							"Thank you for your vote!",
							"Here's what you got :",
							"",
							utils.Joinln(texts...),
						),
					).
					WithEmbedFooter(cmd.deps.Footer()),
			).
			WithEphemeral(true),
	)
}

// dailyLoot draws one daily reward: five draws from the loot table, Liens
// at most once, their amount centred on 120 Ⱡ per day of the weekly streak.
func dailyLoot(r *rand.Rand, streak int64) []interface{} {
	lootTable := loottables.New(
		item.New(&loots.Liens{}, 10).
			OnlyDropOnce().
			WithAmountRange(100, 1500, 1).
			WithRepartitionFunc(
				item.RepartitionGaussian(int(120*(streak%7+1)), 50),
			),
		item.New(item.Nothing{}, 20),
	)
	return lootTable.ChooseRandomItems(r, 5)
}
