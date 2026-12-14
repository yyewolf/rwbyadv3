package dungeons

import (
	"context"
	"errors"
	"math/rand"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/activities"

	"github.com/skudra-go/ant"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

const (
	commandName        = "dungeons"
	commandDescription = "All commands for dungeons!"
)

var (
	// ErrNoCard is returned by EnterRun when the player has no selected
	// card: the run fights with one.
	ErrNoCard = errors.New("dungeons: the player has no selected card")

	// ErrNoUses is returned by EnterRun when the player has no dungeon uses
	// left this reset.
	ErrNoUses = errors.New("dungeons: the player has no dungeon uses left")
)

type beginCommand struct {
	deps *deps.Deps
}

func Command(deps *deps.Deps) builder.Command {
	var cmd beginCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Dungeons",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "enter",
					Description: "Enter the dungeon!",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/dungeons/enter", cmd.HandleCommand)
		},
	}
}

// Commands returns the dungeons commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		Command(deps),
	}
}

// EnterRun starts — or resumes — the player's dungeon run and returns the
// row. resumed says an active run was already there: the Activity opens on
// it and no use is consumed. The whole check happens in one transaction
// holding the player's limits row for update, so two handlers racing
// consume one use and create one run: the second sees the first's run and
// resumes it. ErrNoCard without a selected card, ErrNoUses without uses.
func EnterRun(ctx context.Context, db *models.DB, playerID, guildID, channelID string, resetAfter time.Duration) (*models.Dungeon, bool, error) {
	var run *models.Dungeon
	resumed := false
	err := db.Tx(ctx, func(tx *models.DB) error {
		// The limits row is the queue both handlers line up on.
		limits, err := tx.PlayerLimits.
			Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		// An active run: the Activity resumes it, no use consumed.
		active, err := tx.Dungeons.
			Where(
				ant.Eq(&models.Dungeons.PlayerID, playerID),
				ant.Eq(&models.Dungeons.Status, models.DungeonActive),
			).
			Single(ctx)
		if err == nil {
			run, resumed = active, true
			return nil
		}
		if !models.IsNotFound(err) {
			return err
		}

		// The run fights with the card selected now, recorded on the row:
		// changing /select mid-run does not change it.
		player, err := models.WithSelectedCard(tx.Players.Where(ant.Eq(&models.Players.ID, playerID))).Single(ctx)
		if err != nil {
			return err
		}
		if player.SelectedCard == nil {
			return ErrNoCard
		}
		if limits.DungeonsLeft <= 0 {
			return ErrNoUses
		}

		limits.DungeonsLeft--
		if limits.DungeonsResetAt.IsZero() {
			limits.DungeonsResetAt = time.Now().Add(resetAfter)
		}
		if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{limits},
			ant.F(&models.PlayerLimits.DungeonsLeft),
			ant.F(&models.PlayerLimits.DungeonsResetAt),
		); err != nil {
			return err
		}

		run = &models.Dungeon{
			PlayerID:   player.ID,
			Seed:       rand.Int63(),
			GuildID:    guildID,
			ChannelID:  channelID,
			CardID:     player.SelectedCard.ID,
			LastSeenAt: time.Now(),
		}
		return tx.Dungeons.Insert(ctx, run)
	})
	if err != nil {
		return nil, false, err
	}
	return run, resumed, nil
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	resetAfter := resetWindow(cmd.deps.Config.Mode)

	guildID := ""
	if id := event.GuildID(); id != nil {
		guildID = id.String()
	}

	_, _, err := EnterRun(event.Ctx, cmd.deps.DB, event.User().ID.String(), guildID, event.Channel().ID().String(), resetAfter)
	if err != nil {
		switch {
		case errors.Is(err, ErrNoCard):
			return event.Respond(
				discord.InteractionResponseTypeCreateMessage,
				discord.NewMessageCreate().
					WithEphemeral(true).
					WithContentf("Pick a card with /select first!"),
			)
		case errors.Is(err, ErrNoUses):
			return event.Respond(
				discord.InteractionResponseTypeCreateMessage,
				discord.NewMessageCreate().
					WithEphemeral(true).
					WithContentf("You have no more dungeons left!"),
			)
		}
		return err
	}

	// The Activity finds the run itself, through the state endpoint. The launch
	// replaces a pending /trade or /open landing in the same instance.
	return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, event.ApplicationCommandInteraction,
		models.ActivityLaunch{Kind: models.LaunchArena})
}

// resetWindow is how long after a player's first dungeon of a window their
// dungeons come back: a day in production, five minutes elsewhere so
// testers are not locked out.
func resetWindow(mode values.Mode) time.Duration {
	if mode != values.Prod {
		return 5 * time.Minute
	}
	return 24 * time.Hour
}
