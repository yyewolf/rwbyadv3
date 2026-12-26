package rewards

import (
	"errors"
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/dice"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	dailyName        = "daily"
	dailyDescription = "Get a daily reward for voting on Top.GG"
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
			Name:        dailyName,
			Description: dailyDescription,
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

	amount := dailyLiens(dice.Source(), daily.Streak)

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

		if amount > 0 {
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
						strings.Join([]string{
							"Thank you for your vote!",
							"Here's what you got :",
							"",
							strings.Join(texts, "\n"),
						}, "\n"),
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

// dailyLiensChance is how often a claim pays Liens. It is the 89% the old
// five draw table paid, rounded.
const dailyLiensChance = 0.89

// dailyTable is one claim's loot: a chance of Liens centred on 120 Ⱡ per
// day of the weekly streak, held between 100 and 1500.
func dailyTable(streak int64) lootkit.Entry[string] {
	mean := float64(120 * (streak%7 + 1))
	return lootkit.Chance(dailyLiensChance, lootkit.Amount("liens", lootkit.Clamp(lootkit.Normal(mean, 50), 100, 1500)))
}

// dailyLiens rolls one claim from r and returns the Liens it pays, 0 when
// it pays none.
func dailyLiens(r lootkit.Source, streak int64) int {
	return lootkit.Count(lootkit.Roll(r, dailyTable(streak)), "liens")
}
