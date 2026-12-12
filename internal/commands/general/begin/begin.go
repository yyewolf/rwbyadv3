package begin

import (
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/sirupsen/logrus"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "begin"
	commandDescription = "Begin your adventure!"

	componentId         = "begin/{player_id}/{page}/{action}"
	componentActionPrev = "prev"
	componentActionNext = "next"
)

type beginCommand struct {
	app interfaces.App
}

func BeginCommand(menus *builder.MenuStore, app interfaces.App) *builder.Command {
	var cmd beginCommand

	cmd.app = app

	return builder.NewCommand(
		builder.WithCommandName(commandName),
		builder.WithDescription(commandDescription),
		builder.WithRegisterFunc(func(h *handler.Mux) error {
			h.Command("/"+commandName, builder.WithContext(
				cmd.app,
				cmd.HandleCommand,
			))

			h.ButtonComponent("/"+componentId, builder.WithContextD(
				app,
				cmd.HandleInteraction,
				builder.WithPlayer(),
			))
			return nil
		}),
		builder.WithSlashCommand(discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		}),
	)
}

func (cmd *beginCommand) HandleCommand(logger *logrus.Entry, event *handler.CommandEvent) error {
	_, err := cmd.app.Db().Players.Find(event.Ctx, event.User().ID.String())
	if err != nil && !models.IsNotFound(err) {
		return utils.CommandError(logger, event, err)
	} else if err == nil {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithContentf("You already have an account!").
				WithEphemeral(true),
		)
	}

	playerID := event.User().ID.String()

	player := models.NewPlayer(playerID, event.User().Username)
	player.ExperiencePointsThreshold = player.GetNextLevelXP()

	err = cmd.app.Db().Tx(event.Ctx, func(tx *models.DB) error {
		if err := tx.Players.Insert(event.Ctx, player); err != nil {
			return err
		}

		if err := tx.GithubStars.Insert(event.Ctx, &models.GithubStar{PlayerID: playerID}); err != nil {
			return err
		}

		return tx.PlayerLimits.Insert(event.Ctx, &models.PlayerLimit{PlayerID: playerID, DungeonsLeft: 3})
	})
	if err != nil {
		return utils.CommandError(logger, event, err)
	}

	embed, components := cmd.generator(player, 0)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(components),
	)
}

func (cmd *beginCommand) HandleInteraction(logger *logrus.Entry, data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	action := event.Vars["action"]
	page, _ := strconv.Atoi(event.Vars["page"])

	event.DeferUpdateMessage()
	if playerID != event.User().ID.String() {
		return nil
	}

	switch action {
	case componentActionNext:
		page++
	case componentActionPrev:
		page--
	default:
	}

	currentPlayer := event.Ctx.Value(builder.NewPlayerKey).(*models.Player)

	embed, components := cmd.generator(currentPlayer, page)

	_, err := event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(embed).
			AddComponents(components),
	)
	return err
}
