package dungeons

import (
	"math/rand"
	"net/url"
	"time"

	"github.com/skudra-go/ant"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

const (
	commandName        = "dungeons"
	commandDescription = "All commands for dungeons!"
)

type beginCommand struct {
	app interfaces.App
}

func Command(app interfaces.App) builder.Command {
	var cmd beginCommand

	cmd.app = app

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
func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		Command(app),
	}
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID, models.WithLimits)
	if err != nil {
		return err
	}

	dungeon, err := cmd.app.Db().Dungeons.
		Where(ant.Eq(&models.Dungeons.PlayerID, currentPlayer.ID)).
		OrderBy(&models.Dungeons.CreatedAt).
		First(event.Ctx)
	if err != nil && !models.IsNotFound(err) {
		return err
	}

	// Check if player has an active dungeon
	if err == nil {
		dungeonUri, err := url.JoinPath(cmd.app.Config().App.BaseURI, "/dungeons/", dungeon.ID.String())
		if err != nil {
			return err
		}

		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithEmbeds(
					discord.NewEmbed().
						WithTitle("Dungeon").
						WithDescriptionf("You had unfinished business ! Join it [here](%s)!", dungeonUri).
						WithColor(cmd.app.Config().App.BotColor).
						WithEmbedFooter(cmd.app.Footer()),
				),
		)
	}

	if currentPlayer.Limits.DungeonsLeft <= 0 {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithEphemeral(true).
				WithContentf("You have no more dungeons left!"),
		)
	}

	currentPlayer.Limits.DungeonsLeft--
	if currentPlayer.Limits.DungeonsResetAt.IsZero() {
		if cmd.app.Config().Mode == values.Prod {
			currentPlayer.Limits.DungeonsResetAt = time.Now().Add(24 * time.Hour)
		} else {
			currentPlayer.Limits.DungeonsResetAt = time.Now().Add(5 * time.Minute)
		}
	}

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		_, err := tx.PlayerLimits.UpdateMany(event.Ctx, []*models.PlayerLimit{currentPlayer.Limits},
			ant.F(&models.PlayerLimits.DungeonsLeft),
			ant.F(&models.PlayerLimits.DungeonsResetAt),
		)
		if err != nil {
			return err
		}

		dungeon = &models.Dungeon{PlayerID: currentPlayer.ID, Seed: rand.Int63()}

		return tx.Dungeons.Insert(event.Ctx, dungeon)
	})
	if err != nil {
		return err
	}

	dungeonUri, err := url.JoinPath(cmd.app.Config().App.BaseURI, "/dungeons/", dungeon.ID.String())
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Dungeon").
					WithDescriptionf("Dungeon has been created, you can join it [here](%s)!", dungeonUri).
					WithColor(cmd.app.Config().App.BotColor).
					WithEmbedFooter(cmd.app.Footer()),
			),
	)
}
