package roleplay

import (
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

const (
	rollName        = "roll"
	rollDescription = "Roll a number between two bounds"

	// Roll defaults: v2 used 1–10, a d100 suits roleplay checks better.
	defaultRollMin = 1
	defaultRollMax = 100
)

// errRollBounds is returned by rollBetween when the bounds are inverted.
var errRollBounds = errors.New("roleplay: min is greater than max")

type rollCommand struct {
	deps *deps.Deps
}

// RollCommand builds the /roll command.
func RollCommand(deps *deps.Deps) builder.Command {
	var cmd rollCommand

	cmd.deps = deps

	return builder.Command{
		Menu: menuName,
		Create: discord.SlashCommandCreate{
			Name:        rollName,
			Description: rollDescription,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionInt{
					Name:        "min",
					Description: "Lowest number (default 1)",
					MinValue:    new(1),
				},
				discord.ApplicationCommandOptionInt{
					Name:        "max",
					Description: "Highest number (default 100)",
					MinValue:    new(1),
				},
			},
		},
		Handler: cmd.HandleCommand,
	}
}

// rollBetween draws uniformly from [min, max] inclusive. It errors instead of
// panicking when min > max. Discord clamps both /roll options to at least 1,
// so the span always fits an int in practice.
func rollBetween(rng *rand.Rand, min, max int) (int, error) {
	if min > max {
		return 0, errRollBounds
	}
	return min + rng.Intn(max-min+1), nil
}

func (cmd *rollCommand) HandleCommand(event *handler.CommandEvent) error {
	data := event.SlashCommandInteractionData()

	min := defaultRollMin
	if v, ok := data.OptInt("min"); ok {
		min = v
	}
	max := defaultRollMax
	if v, ok := data.OptInt("max"); ok {
		max = v
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	n, err := rollBetween(rng, min, max)
	if err != nil {
		return event.CreateMessage(ephemeral("The lowest number must be at most the highest..."))
	}

	return event.CreateMessage(public(
		fmt.Sprintf("%s rolled **%d** (%d–%d)", event.User().EffectiveName(), n, min, max),
	))
}
