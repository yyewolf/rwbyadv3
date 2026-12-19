package notifications

import (
	"context"
	"log/slog"
	"math"
	"math/rand"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stats"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// PlayerLevelUpArgs grants the rewards of the levels a player just gained,
// then queues the DM that tells them. It is unique per player and level,
// so the rewards are never granted twice.
type PlayerLevelUpArgs struct {
	PlayerID    string `json:"player_id"`
	LevelBefore int64  `json:"level_before"`
	Level       int64  `json:"level"`
}

func (PlayerLevelUpArgs) Kind() string { return "notify_player_level_up" }

func DispatchPlayerLevelUp(deps *deps.Deps, p *models.Player, levelBefore int64) {
	_, err := deps.Jobs.Insert(context.Background(), PlayerLevelUpArgs{
		PlayerID:    p.ID,
		LevelBefore: levelBefore,
		Level:       p.Level,
	}, jobs.Unique())
	if err != nil {
		slog.Error("could not queue player level up", "err", err, "player_id", p.ID)
	}
}

type PlayerLevelUpRewards struct {
	Boxes        int
	RareBoxes    int
	Liens        int64
	Dust         int
	Backpacks    int
	SpecialBoxes []string
}

// rollIntn and rollInt63n draw the level-up rewards' amounts. Tests swap
// them to pin the rewards' bounds.
var (
	rollIntn   = rand.Intn
	rollInt63n = rand.Int63n
)

func rollRewards(level, levelBefore int64, now time.Time) PlayerLevelUpRewards {
	var rewards PlayerLevelUpRewards

	levelEarned := level - levelBefore
	for i := int64(0); i < levelEarned; i++ {
		// 12.5% chance of getting lootboxes
		if stats.HasChance(12.5) {
			amount := rollIntn(int(math.Sqrt(float64(level)))) + 1
			rewards.Boxes += amount
		}

		// 6.5% chance of getting rare lootboxes
		if stats.HasChance(6.5) {
			amount := rollIntn(int(math.Sqrt(float64(level)))) + 1
			rewards.RareBoxes += amount
		}

		// Get liens every level
		rewards.Liens += rollInt63n(153+(level-i+1)*6) + 54

		// Every 25th level grants a special box for a random card type,
		// picked with the weighted pick (scarcity, newness and seasons).
		if (level-i)%25 == 0 {
			if card := lootbox.Pick(cards.Cards, "", now); card != nil {
				rewards.SpecialBoxes = append(rewards.SpecialBoxes, card.ID)
			}
		}

		// Every 10 levels
		// The level gained this step is level-i, the same one the
		// every-25-levels box above tests.
		if (level-i)%10 == 0 {
			// One dust crystal is guaranteed at each crossing; the roll
			// below only ever adds one more on top of it.
			rewards.Dust++

			// 17.5% chance of one more crystal
			if stats.HasChance(17.5) {
				rewards.Dust++
			}

			// 10% chance
			if stats.HasChance(10) {
				rewards.Backpacks++
			}
		}
	}

	return rewards
}

type playerLevelUpWorker struct {
	river.WorkerDefaults[PlayerLevelUpArgs]
	n *NotificationsRepository
}

func (w *playerLevelUpWorker) Work(ctx context.Context, job *river.Job[PlayerLevelUpArgs]) error {
	rewards := rollRewards(job.Args.Level, job.Args.LevelBefore, time.Now())

	var player *models.Player
	err := w.n.deps.DB.Tx(ctx, func(tx *models.DB) error {
		boxes := make([]*models.LootBox, 0, rewards.Boxes+rewards.RareBoxes)
		for range rewards.Boxes {
			boxes = append(boxes, &models.LootBox{PlayerID: job.Args.PlayerID, Type: models.LootBoxClassic})
		}
		for range rewards.RareBoxes {
			boxes = append(boxes, &models.LootBox{PlayerID: job.Args.PlayerID, Type: models.LootBoxRare})
		}
		for _, cardTypeID := range rewards.SpecialBoxes {
			boxes = append(boxes, &models.LootBox{
				PlayerID:   job.Args.PlayerID,
				Type:       models.LootBoxSpecial,
				CardTypeID: &cardTypeID,
			})
		}

		if len(boxes) > 0 {
			if err := tx.LootBoxes.Insert(ctx, boxes...); err != nil {
				return err
			}
			boxEvents := make([]ledger.Event, 0, len(boxes))
			for _, b := range boxes {
				data := map[string]any{"box": string(b.Type)}
				if b.CardTypeID != nil {
					data["card"] = *b.CardTypeID
				}
				boxEvents = append(boxEvents, ledger.Event{
					Kind:     ledger.KindBoxGiven,
					Source:   ledger.SourceLevelup,
					PlayerID: job.Args.PlayerID,
					Data:     data,
				})
			}
			if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
				return err
			}
		}

		// The rewards are granted through the ledger, one event per balance;
		// the backpack upgrade is not a balance and stays a plain update.
		if err := ledger.Liens(ctx, tx, job.Args.PlayerID, rewards.Liens, ledger.SourceLevelup); err != nil {
			return err
		}
		if err := ledger.Dust(ctx, tx, job.Args.PlayerID, int64(rewards.Dust), ledger.SourceLevelup); err != nil {
			return err
		}
		if err := ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindPlayerLevelup,
			Source:   ledger.SourceLevelup,
			PlayerID: job.Args.PlayerID,
			Data:     map[string]any{"from": job.Args.LevelBefore, "to": job.Args.Level},
		}); err != nil {
			return err
		}

		updated, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, job.Args.PlayerID)).
			UpdateReturning(ctx,
				ant.Inc(&models.Players.BackpackLevel, int64(rewards.Backpacks)),
			)
		if err != nil {
			return err
		}

		if len(updated) == 0 {
			return ant.ErrNotFound
		}

		player = updated[0]

		return nil
	})
	if err != nil {
		return err
	}

	// The rewards are committed: from here on, never fail the job, or a retry
	// would grant them again.
	dispatchDm(ctx, w.n.deps, job.Args.PlayerID, DmCategoryLevelUp, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Congratulations !").
				WithDescriptionf(
					utils.Joinln(
						"<@%s>, you leveled up!",
						"Level : **%d**.",
						"XP : **%d/%d**",
						"",
						"You earned :",
						"%d Box(es)",
						"%d Rare Box(es)",
						"%d Special Box(es)",
						"%d Ⱡ (Liens)",
						"%d Backpack(s)",
						"%d Dust crystal(s)",
					),
					job.Args.PlayerID,
					player.Level,
					player.ExperiencePoints, player.ExperiencePointsThreshold,
					rewards.Boxes,
					rewards.RareBoxes,
					len(rewards.SpecialBoxes),
					rewards.Liens,
					rewards.Backpacks,
					rewards.Dust,
				).
				WithColor(w.n.deps.Config.App.BotColor),
		),
	)

	return nil
}
