package daily

import (
	"errors"
	"math/rand"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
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
		return cmd.notVoted(event)
	}

	list := dailyLoot(rand.New(rand.NewSource(rand.Int63())), daily.Streak)

	texts := make([]string, 0)

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// Claim the vote first, with a conditional update: of two /daily
		// racing on one vote, only the one that flips it pays out.
		n, err := tx.Dailies.
			Where(ant.Eq(&models.Dailies.ID, daily.ID), ant.Eq(&models.Dailies.HasVoted, true)).
			Update(event.Ctx, ant.Set(&models.Dailies.HasVoted, false))
		if err != nil {
			return err
		}
		if n == 0 {
			return errAlreadyClaimed
		}

		// The claim is recorded first: the loot below names its own
		// sources, and this row says the daily itself was claimed, with
		// the day of the streak it pays.
		if err := ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:     ledger.KindDailyClaimed,
			Source:   ledger.SourceDaily,
			PlayerID: player.ID,
			Data:     map[string]any{"streak": daily.Streak},
		}); err != nil {
			return err
		}

		for _, loot := range list {
			if loot, ok := loot.(loots.Loot); ok {
				if err := loot.PickedUp(event.Ctx, tx, player); err != nil {
					return err
				}
				texts = append(texts, loot.RewardText(list))
			}
		}
		return nil
	})
	if errors.Is(err, errAlreadyClaimed) {
		return cmd.notVoted(event)
	}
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

// errAlreadyClaimed says another /daily claimed this vote first.
var errAlreadyClaimed = errors.New("daily already claimed")

// notVoted tells the player to vote, with a button to the vote page.
func (cmd *dailyCommand) notVoted(event *handler.CommandEvent) error {
	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(ui.Embed(cmd.deps, "Daily Reward :").
			WithDescription("You have no vote to claim: vote, then run this again to get your reward !")).
		AddActionRow(discord.NewLinkButton("Vote", cmd.deps.Config.VoteURL())).
		WithEphemeral(true)))
}

// dailyLoot draws one daily reward: five draws from the loot table, Liens
// at most once, their amount centred on 120 Ⱡ per day of the weekly streak.
func dailyLoot(r *rand.Rand, streak int64) []interface{} {
	lootTable := loottables.New(
		item.New(&loots.Liens{Source: ledger.SourceDaily}, 10).
			OnlyDropOnce().
			WithAmountRange(100, 1500, 1).
			WithRepartitionFunc(
				item.RepartitionGaussian(int(120*(streak%7+1)), 50),
			),
		item.New(item.Nothing{}, 20),
	)
	return lootTable.ChooseRandomItems(r, 5)
}
