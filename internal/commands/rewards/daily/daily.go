package daily

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/pkg/loottables"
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

		if amount := liensTotal(list); amount > 0 {
			if err := ledger.Liens(event.Ctx, tx, player.ID, int64(amount), ledger.SourceDaily); err != nil {
				return err
			}
			texts = append(texts, fmt.Sprintf("You found **%d Ⱡ** (Liens)!", amount))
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

// liens is the daily's one loot: an amount of Liens.
type liens struct{ amount int }

func (l *liens) SetAmount(n int) { l.amount = n }
func (l *liens) GetAmount() int  { return l.amount }

// newLiens makes a liens draw. It burns 16 bytes of the source, as the
// loot it replaced did for an id, so the seeded draws the rulebook pins
// stay the same.
func newLiens(r *rand.Rand) *liens {
	r.Read(make([]byte, 16))
	return &liens{}
}

// dailyLoot draws one daily reward: five draws from the loot table, Liens
// at most once, their amount centred on 120 Ⱡ per day of the weekly streak.
func dailyLoot(r *rand.Rand, streak int64) []*liens {
	lootTable := loottables.New(
		loottables.NewItem(10, newLiens).
			OnlyDropOnce().
			WithAmountRange(100, 1500, 1).
			WithDistribution(loottables.Gaussian(int(120*(streak%7+1)), 50)),
		loottables.Nothing[*liens](20),
	)
	return lootTable.ChooseRandomItems(r, 5)
}

// liensTotal sums the Liens a daily draw pays.
func liensTotal(list []*liens) int {
	total := 0
	for _, l := range list {
		total += l.amount
	}
	return total
}
