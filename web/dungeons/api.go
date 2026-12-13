package dungeons

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"slices"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/loots"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/utils"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
)

type DungeonInput struct {
	DungeonID string `path:"dungeonId" format:"uuid"`
}

type DungeonOutput struct {
	Body *dungeons.Dungeon
}

func GetDungeon(deps *deps.Deps) func(context.Context, *DungeonInput) (*DungeonOutput, error) {
	return func(ctx context.Context, in *DungeonInput) (*DungeonOutput, error) {
		session := session.GetSessionFromContext(ctx)
		player := session.Player

		dungeonId, err := uuid.Parse(in.DungeonID)
		if err != nil {
			slog.Error(err.Error(), "user_id", player.ID, "dungeon_id", dungeonId)
			return nil, api.InternalError("")
		}

		dungeon, err := deps.DB.Dungeons.Find(ctx, dungeonId)
		if err != nil {
			slog.Error(err.Error(), "user_id", player.ID, "dungeon_id", dungeonId)
			return nil, api.InternalError("")
		}

		if dungeon.PlayerID != player.ID {
			slog.Error("Dungeon is not owned by player", "user_id", player.ID, "dungeon_id", dungeon.ID)
			return nil, api.InternalError("")
		}

		r := rand.New(rand.NewSource(dungeon.Seed))
		d := dungeons.NewDungeon(r)

		slog.Info("Get Dungeon", "user_id", player.ID, "dungeon_id", dungeon.ID)

		return &DungeonOutput{Body: d}, nil
	}
}

type EndDungeonRequest struct {
	Loots []string `json:"loots" required:"false" nullable:"true" doc:"IDs of the loots picked up, in order"`
}

type EndDungeonInput struct {
	DungeonInput
	Body EndDungeonRequest
}

func EndDungeon(deps *deps.Deps) func(context.Context, *EndDungeonInput) (*DungeonOutput, error) {
	return func(ctx context.Context, in *EndDungeonInput) (*DungeonOutput, error) {
		req := in.Body

		session := session.GetSessionFromContext(ctx)
		player := session.Player

		dungeonId, err := uuid.Parse(in.DungeonID)
		if err != nil {
			slog.Error(err.Error(), "user_id", player.ID, "dungeon_id", dungeonId)
			return nil, api.InternalError("")
		}

		dungeon, err := deps.DB.Dungeons.Find(ctx, dungeonId)
		if err != nil {
			slog.Error(err.Error(), "user_id", player.ID, "dungeon_id", dungeonId)
			return nil, api.InternalError("")
		}

		if dungeon.PlayerID != player.ID {
			slog.Error("Dungeon is not owned by player", "user_id", player.ID, "dungeon_id", dungeon.ID)
			return nil, api.InternalError("")
		}

		r := rand.New(rand.NewSource(dungeon.Seed))
		d := dungeons.NewDungeon(r)

		var pickedUpLoots []interface{}
		err = deps.DB.Tx(ctx, func(tx *models.DB) error {
			for _, loot := range d.Loots {
				if !slices.Contains(req.Loots, loot.GetID()) {
					continue
				}
				if loot.GetType() == "exit" && loot.GetID() != req.Loots[len(req.Loots)-1] {
					return fmt.Errorf("exit loot must be the last loot")
				}

				err = loot.PickedUp(ctx, tx, player)
				if err != nil {
					return err
				}

				pickedUpLoots = append(pickedUpLoots, loot)
			}

			return tx.Dungeons.DeleteByID(ctx, dungeon.ID)
		})
		if err != nil {
			slog.Error(err.Error(), "user_id", player.ID, "dungeon_id", dungeon.ID)
			return nil, api.InternalError("")
		}

		texts := make([]string, 0)
		for _, loot := range loots.DungeonLoots {
			texts = append(texts, loot.RewardText(pickedUpLoots))
		}

		// remove empty texts
		texts = slices.DeleteFunc(texts, func(s string) bool {
			return s == ""
		})

		notifications.DispatchDm(deps, player, notifications.DmCategoryDungeons, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Dungeon End").
					WithColor(deps.Config.App.BotColor).
					WithDescription(
						utils.Joinln(
							"Congratulations! You have completed the dungeon. Here are your rewards:",
							"",
							utils.Joinln(texts...),
						),
					).
					WithEmbedFooter(deps.Footer()),
			),
		)

		slog.Info("End Dungeon Correctly", "user_id", player.ID, "dungeon_id", dungeon.ID, "loot", pickedUpLoots)

		return &DungeonOutput{Body: d}, nil
	}
}

func GetDebugMap(deps *deps.Deps) func(context.Context, *struct{}) (*DungeonOutput, error) {
	return func(context.Context, *struct{}) (*DungeonOutput, error) {
		r := rand.New(rand.NewSource(5))
		d := dungeons.NewDungeon(r)

		return &DungeonOutput{Body: d}, nil
	}
}
