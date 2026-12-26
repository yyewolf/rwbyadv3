package missions

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// ExpeditionEndArgs completes one expedition: it grants the rewards, makes
// the card available again and tells the player. Jobs are unique per
// expedition, and River persists them, so a restart loses nothing.
type ExpeditionEndArgs struct {
	ExpeditionID uuid.UUID `json:"expedition_id"`
}

func (ExpeditionEndArgs) Kind() string { return "expedition_end" }

// Deps is what the mission workers read: the expeditions, cards and players
// from the database, the job client the ends and the result DM are queued
// on, and the backpack size and card art from the config.
type Deps struct {
	// Rand rolls the expedition rewards and card XP; RegisterWorkers
	// refuses a nil one.
	Rand   lootkit.Source
	DB     *models.DB
	Jobs   *jobs.Client
	Config *env.Config
}

type expeditionEndWorker struct {
	river.WorkerDefaults[ExpeditionEndArgs]
	d Deps
}

func (w *expeditionEndWorker) Work(ctx context.Context, job *river.Job[ExpeditionEndArgs]) error {
	return endExpedition(ctx, w.d, job.Args.ExpeditionID)
}

// RegisterWorkers adds the worker that brings the cards back, and queues an
// end for every active expedition: a restart may have lost some, and unique
// inserts skip those that still have one. Call once, before the job client
// starts.
func RegisterWorkers(workers *river.Workers, d Deps) {
	if d.Rand == nil {
		panic("missions: RegisterWorkers without a random source")
	}
	river.AddWorker(workers, &expeditionEndWorker{d: d})
	scheduleActiveEnds(context.Background(), d)
}

// scheduleEnd queues the end of an expedition; inserting it twice is a no-op.
func scheduleEnd(ctx context.Context, queue *jobs.Client, id uuid.UUID, endsAt time.Time) error {
	_, err := queue.Insert(ctx, ExpeditionEndArgs{ExpeditionID: id}, jobs.UniqueAt(endsAt))

	return err
}

// scheduleActiveEnds queues an end job for every active expedition.
func scheduleActiveEnds(ctx context.Context, d Deps) {
	expeditions, err := d.DB.Expeditions.
		Where(ant.Eq(&models.Expeditions.Status, models.ExpeditionActive)).
		All(ctx)
	if err != nil {
		slog.Error("could not list the active expeditions to schedule their ends", "err", err)
		return
	}

	for _, expedition := range expeditions {
		if err := scheduleEnd(ctx, d.Jobs, expedition.ID, expedition.EndsAt); err != nil {
			slog.Error("could not schedule the end of an expedition", "err", err, "expedition_id", expedition.ID)
		}
	}
}

// endExpedition settles one expedition. The rewards are granted in one
// transaction, together with the card coming back and the expedition being
// marked done.
func endExpedition(ctx context.Context, d Deps, id uuid.UUID) error {
	// Advisory read, only to wait for the right time without opening a
	// transaction. The transaction below re-reads everything it settles.
	expedition, err := d.DB.Expeditions.
		Where(ant.Eq(&models.Expeditions.ID, id)).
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

	err = d.DB.Tx(ctx, func(tx *models.DB) error {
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
		boxesLeft := max(player.FreeSlots(d.Config.App.BackpackSize, count), 0)

		cardXP := card.GetXPReward(d.Rand, missionCardXPMultiplier, player.XPBoostActive(time.Now()))
		rewards := rollRewards(d.Rand, locked.Kind, cardXP, card.Level, boxesLeft)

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
		notifications.DispatchCardLevelUp(d.Jobs, result.player, result.card)
	}

	dispatchResult(d, result)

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
func dispatchResult(d Deps, result expeditionResult) {
	notifications.DispatchDm(d.Jobs, result.player, notifications.DmCategoryMissions,
		discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Your card is back !").
					WithDescription(strings.Join([]string{
						fmt.Sprintf("`%s`", result.card.FullString()),
						"",
						strings.Join(RewardStory(result.kind, result.flavor, result.rewards), "\n"),
					}, "\n")).
					WithThumbnail(cards.IconURI(d.Config.App.BaseURI, result.card.CardType)).
					WithColor(d.Config.App.BotColor),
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
