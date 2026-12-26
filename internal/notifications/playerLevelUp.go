package notifications

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dice"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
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

// DispatchPlayerLevelUp queues the job granting the levels' rewards.
func DispatchPlayerLevelUp(queue *jobs.Client, p *models.Player, levelBefore int64) {
	_, err := queue.Insert(context.Background(), PlayerLevelUpArgs{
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

// levelLoot names what one gained level can pay.
type levelLoot string

const (
	boxLoot      levelLoot = "box"
	rareLoot     levelLoot = "rare box"
	liensLoot    levelLoot = "liens"
	dustLoot     levelLoot = "dust"
	backpackLoot levelLoot = "backpack"
)

// levelTable is what gaining one level pays: a 12.5% chance of classic
// boxes and a 6.5% chance of rare ones, up to the square root of reached
// (the level the jump ends on) each, Liens for the level gained, and on
// every tenth gained level a guaranteed dust crystal, a 17.5% chance of a
// second and a 10% chance of a backpack extension.
func levelTable(gained, reached int64) lootkit.Entry[levelLoot] {
	boxes := lootkit.Uniform(1, max(1, int(math.Sqrt(float64(reached)))))
	entries := []lootkit.Entry[levelLoot]{
		lootkit.Chance(lootkit.Percent(12.5), lootkit.Amount(boxLoot, boxes)),
		lootkit.Chance(lootkit.Percent(6.5), lootkit.Amount(rareLoot, boxes)),
		lootkit.Amount(liensLoot, lootkit.Uniform(54, 206+6*int(gained+1))),
	}
	if gained%10 == 0 {
		entries = append(entries,
			lootkit.Item(dustLoot),
			lootkit.Chance(lootkit.Percent(17.5), lootkit.Item(dustLoot)),
			lootkit.Chance(lootkit.Percent(10), lootkit.Item(backpackLoot)),
		)
	}
	return lootkit.All(entries...)
}

// rollRewards rolls every level gained between levelBefore and level from r,
// plus the special card box every 25th level grants, picked with the
// weighted pick (scarcity, newness and seasons).
func rollRewards(r lootkit.Source, level, levelBefore int64, now time.Time) PlayerLevelUpRewards {
	var rewards PlayerLevelUpRewards
	for gained := level; gained > levelBefore; gained-- {
		drops := lootkit.Roll(r, levelTable(gained, level))
		rewards.Boxes += lootkit.Count(drops, boxLoot)
		rewards.RareBoxes += lootkit.Count(drops, rareLoot)
		rewards.Liens += int64(lootkit.Count(drops, liensLoot))
		rewards.Dust += lootkit.Count(drops, dustLoot)
		rewards.Backpacks += lootkit.Count(drops, backpackLoot)

		if gained%25 == 0 {
			if card := lootbox.Pick(cards.Cards, "", now); card != nil {
				rewards.SpecialBoxes = append(rewards.SpecialBoxes, card.ID)
			}
		}
	}
	return rewards
}

type playerLevelUpWorker struct {
	river.WorkerDefaults[PlayerLevelUpArgs]
	d Deps
}

func (w *playerLevelUpWorker) Work(ctx context.Context, job *river.Job[PlayerLevelUpArgs]) error {
	rewards := rollRewards(dice.Source(), job.Args.Level, job.Args.LevelBefore, time.Now())

	var player *models.Player
	err := w.d.DB.Tx(ctx, func(tx *models.DB) error {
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
	dispatchDm(ctx, w.d.Jobs, job.Args.PlayerID, DmCategoryLevelUp, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Congratulations !").
				WithDescriptionf(
					strings.Join([]string{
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
					}, "\n"),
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
				WithColor(w.d.Config.App.BotColor),
		),
	)

	return nil
}
