package missions

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// ExpeditionEndArgs completes one expedition: it grants the rewards, makes
// the card available again and tells the player. Jobs are unique per
// expedition, and River persists them, so a restart loses nothing.
type ExpeditionEndArgs struct {
	ExpeditionID uuid.UUID `json:"expedition_id"`
}

func (ExpeditionEndArgs) Kind() string { return "expedition_end" }

type expeditionEndWorker struct {
	river.WorkerDefaults[ExpeditionEndArgs]
	cmd *expeditionCommands
}

func (w *expeditionEndWorker) Work(ctx context.Context, job *river.Job[ExpeditionEndArgs]) error {
	return w.cmd.endExpedition(ctx, job)
}

// scheduleEnd queues the end of an expedition; inserting it twice is a no-op.
func (cmd *expeditionCommands) scheduleEnd(ctx context.Context, id uuid.UUID, endsAt time.Time) error {
	return scheduleEnd(ctx, cmd.deps, id, endsAt)
}

// scheduleEnd queues the end of an expedition with d's job client.
func scheduleEnd(ctx context.Context, d *deps.Deps, id uuid.UUID, endsAt time.Time) error {
	opts := jobs.Unique()
	opts.ScheduledAt = endsAt

	_, err := d.Jobs.Insert(ctx, ExpeditionEndArgs{ExpeditionID: id}, opts)

	return err
}

// scheduleActiveEnds queues an end job for every active expedition.
func (cmd *expeditionCommands) scheduleActiveEnds(ctx context.Context) {
	expeditions, err := cmd.deps.DB.Expeditions.
		Where(ant.Eq(&models.Expeditions.Status, models.ExpeditionActive)).
		All(ctx)
	if err != nil {
		slog.Error("could not list the active expeditions to schedule their ends", "err", err)
		return
	}

	for _, expedition := range expeditions {
		if err := cmd.scheduleEnd(ctx, expedition.ID, expedition.EndsAt); err != nil {
			slog.Error("could not schedule the end of an expedition", "err", err, "expedition_id", expedition.ID)
		}
	}
}

// endExpedition settles one expedition. The rewards are granted in one
// transaction, together with the card coming back and the expedition being
// marked done.
func (cmd *expeditionCommands) endExpedition(ctx context.Context, job *river.Job[ExpeditionEndArgs]) error {
	// Advisory read, only to wait for the right time without opening a
	// transaction. The transaction below re-reads everything it settles.
	expedition, err := cmd.deps.DB.Expeditions.
		Where(ant.Eq(&models.Expeditions.ID, job.Args.ExpeditionID)).
		Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			// The card was removed meanwhile and the cascade dropped the
			// expedition: nothing left to reward.
			return nil
		}
		return err
	}

	if expedition.EndsAt.After(time.Now()) {
		return river.JobSnooze(time.Until(expedition.EndsAt))
	}

	logger := slog.Default().
		With("job", "expedition_end").
		With("user_id", expedition.PlayerID).
		With("expedition_id", expedition.ID)

	var result expeditionResult

	err = cmd.deps.DB.Tx(ctx, func(tx *models.DB) error {
		locked, err := tx.Expeditions.
			Where(ant.Eq(&models.Expeditions.ID, expedition.ID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		// A restart or a retry already completed it.
		if locked.Status != models.ExpeditionActive {
			return nil
		}

		card, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, locked.CardID)).
			IncludeOne(&models.Cards.Type).
			Single(ctx)
		if err != nil {
			if models.IsNotFound(err) {
				// The card vanished under us: no rewards, just close it.
				return finishExpedition(ctx, tx, locked)
			}
			return err
		}

		player, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, locked.PlayerID)).
			Single(ctx)
		if err != nil {
			return err
		}

		// The room the boxes have to fit into.
		count, err := tx.PlayerCards(player.ID).Count(ctx)
		if err != nil {
			return err
		}
		boxesLeft := player.MaxSlots(cmd.deps.Config.App.BackpackSize) - count - player.BackpackReservedSlots
		if boxesLeft < 0 {
			boxesLeft = 0
		}

		cardXP := card.GetXPReward(missionCardXPMultiplier, player.XPBoostActive(time.Now()))
		rewards := rollRewards(rand.New(rand.NewSource(time.Now().UnixNano())), locked.Kind, cardXP, card.Level, boxesLeft)

		levelUp := card.GiveXP(rewards.CardXP)
		if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
			ant.F(&models.Cards.ExperiencePoints),
			ant.F(&models.Cards.ExperiencePointsThreshold),
			ant.F(&models.Cards.Level),
		); err != nil {
			return err
		}

		if rewards.Liens > 0 {
			if err := ledger.Liens(ctx, tx, player.ID, rewards.Liens, ledger.SourceMission, ledger.WithRef(locked.ID.String())); err != nil {
				return err
			}
		}

		boxes := make([]*models.LootBox, 0, rewards.ClassicBoxes+rewards.RareBoxes)
		for range rewards.ClassicBoxes {
			boxes = append(boxes, &models.LootBox{PlayerID: player.ID, Type: models.LootBoxClassic})
		}
		for range rewards.RareBoxes {
			boxes = append(boxes, &models.LootBox{PlayerID: player.ID, Type: models.LootBoxRare})
		}
		if len(boxes) > 0 {
			if err := tx.LootBoxes.Insert(ctx, boxes...); err != nil {
				return err
			}
			boxEvents := make([]ledger.Event, 0, len(boxes))
			for _, b := range boxes {
				boxEvents = append(boxEvents, ledger.Event{
					Kind:     ledger.KindBoxGiven,
					Source:   ledger.SourceMission,
					PlayerID: player.ID,
					Data:     map[string]any{"box": string(b.Type)},
				})
			}
			if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
				return err
			}
		}

		// The card is back in the inventory.
		if err := tx.UpdateCard(ctx, card.ID, ant.Set(&models.Cards.Available, true)); err != nil {
			return err
		}

		if err := finishExpedition(ctx, tx, locked); err != nil {
			return err
		}

		result = expeditionResult{kind: locked.Kind, flavor: locked.Flavor, player: player, card: card, rewards: rewards, levelUp: levelUp}

		return nil
	})
	if err != nil {
		logger.Error("failed to complete expedition", "err", err)
		return err
	}

	if result.player == nil {
		// Nothing was settled: it was already done, or the card is gone.
		return nil
	}

	// The rewards are committed: from here on, never fail the job, or a
	// retry would grant them again.
	if result.levelUp {
		notifications.DispatchCardLevelUp(cmd.deps, result.player, result.card)
	}

	cmd.dispatchResult(result)

	return nil
}

// expeditionResult carries what a completed expedition changed, for the
// notifications sent after the transaction commits.
type expeditionResult struct {
	kind    models.ExpeditionKind
	flavor  string
	player  *models.Player
	card    *models.Card
	rewards Rewards
	levelUp bool
}

func finishExpedition(ctx context.Context, tx *models.DB, expedition *models.Expedition) error {
	_, err := tx.Expeditions.
		Where(ant.Eq(&models.Expeditions.ID, expedition.ID)).
		Update(ctx, ant.Set(&models.Expeditions.Status, models.ExpeditionDone))

	return err
}

// dispatchResult queues the DM that tells the player their card is back.
func (cmd *expeditionCommands) dispatchResult(result expeditionResult) {
	notifications.DispatchDm(cmd.deps, result.player, notifications.DmCategoryMissions,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Your card is back !").
					WithDescription(utils.Joinln(
						fmt.Sprintf("`%s`", result.card.FullString()),
						"",
						utils.Joinln(RewardStory(result.kind, result.flavor, result.rewards)...),
					)).
					WithThumbnail(cards.IconURI(cmd.deps.Config.App.BaseURI, result.card.CardType)).
					WithColor(cmd.deps.Config.App.BotColor),
			),
	)
}

// rewardLines renders the rewards as short result lines.
func rewardLines(rewards Rewards) []string {
	lines := []string{earnedLine(rewards)}
	lines = append(lines, extraLines(rewards)...)

	return lines
}

// earnedLine is the single line that says what the expedition paid: it is
// the one a flavour's {earned} placeholder replaces.
func earnedLine(rewards Rewards) string {
	if rewards.Failed {
		return fmt.Sprintf("The hunt failed : your card comes back with **%d** XP and nothing else.", rewards.CardXP)
	}
	return fmt.Sprintf("You earned : **%d** XP and **%d** Ⱡ.", rewards.CardXP, rewards.Liens)
}

// extraLines renders the remaining reward lines: boxes and dropped notes.
func extraLines(rewards Rewards) []string {
	var lines []string
	if rewards.ClassicBoxes > 0 {
		lines = append(lines, fmt.Sprintf("%d Classic Box(es)", rewards.ClassicBoxes))
	}
	if rewards.RareBoxes > 0 {
		lines = append(lines, fmt.Sprintf("%d Rare Box(es)", rewards.RareBoxes))
	}
	if rewards.BoxesDropped {
		lines = append(lines, "Some boxes did not fit in your backpack.")
	}

	return lines
}
