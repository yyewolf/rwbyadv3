package begin

import (
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "begin"
	commandDescription = "Begin your adventure!"

	componentId         = "begin/{player_id}/{page}/{action}"
	componentActionPrev = "prev"
	componentActionNext = "next"
)

type beginCommand struct {
	deps *deps.Deps
}

func BeginCommand(deps *deps.Deps) builder.Command {
	var cmd beginCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent("/"+componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	_, err := cmd.deps.DB.Players.Find(event.Ctx, event.User().ID.String())
	if err != nil && !models.IsNotFound(err) {
		return err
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

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if err := tx.Players.Insert(event.Ctx, player); err != nil {
			return err
		}

		if err := tx.GithubStars.Insert(event.Ctx, &models.GithubStar{PlayerID: playerID}); err != nil {
			return err
		}

		if err := tx.Dailies.Insert(event.Ctx, &models.Daily{PlayerID: playerID}); err != nil {
			return err
		}

		if err := tx.PlayerLimits.Insert(event.Ctx, &models.PlayerLimit{PlayerID: playerID, DungeonsLeft: models.MaxDungeons}); err != nil {
			return err
		}

		// One free Grimm box, so a new player can go on a hunt too.
		return tx.LootBoxes.Insert(event.Ctx, &models.LootBox{PlayerID: playerID, Type: models.LootBoxClassicGrimm})
	})
	if err != nil {
		return err
	}

	embed, components := cmd.generator(player, 0)

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(components),
	)
}

func (cmd *beginCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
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

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	embed, components := cmd.generator(currentPlayer, page)

	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(embed).
			AddComponents(components),
	)
	return err
}
