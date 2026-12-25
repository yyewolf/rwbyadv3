package notifications

import (
	"context"
	"log/slog"
	"strings"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// CardLevelUpArgs tells a player that their card reached a new level.
type CardLevelUpArgs struct {
	PlayerID string    `json:"player_id"`
	CardID   uuid.UUID `json:"card_id"`
	Level    int64     `json:"level"`
}

func (CardLevelUpArgs) Kind() string { return "notify_card_level_up" }

// DispatchCardLevelUp queues the DM telling the player their card leveled up.
func DispatchCardLevelUp(queue *jobs.Client, p *models.Player, c *models.Card) {
	_, err := queue.Insert(context.Background(), CardLevelUpArgs{
		PlayerID: p.ID,
		CardID:   c.ID,
		Level:    c.Level,
	}, jobs.Unique())
	if err != nil {
		slog.Error("could not queue card level up notification", "err", err, "card_id", c.ID)
	}
}

type cardLevelUpWorker struct {
	river.WorkerDefaults[CardLevelUpArgs]
	d Deps
}

func (w *cardLevelUpWorker) Work(ctx context.Context, job *river.Job[CardLevelUpArgs]) error {
	card, err := w.d.DB.Cards.Find(ctx, job.Args.CardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}

	primitive := card.Primitive()

	dispatchDm(ctx, w.d.Jobs, job.Args.PlayerID, DmCategoryCardLevelUp, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Congratulations !").
				WithDescriptionf(
					strings.Join([]string{
						"<@%s>, your **%s** has leveled up!",
						"Level : **%d**.",
						"XP : **%d/%d**",
					}, "\n"),
					job.Args.PlayerID, primitive.Name,
					card.Level,
					card.ExperiencePoints, card.ExperiencePointsThreshold,
				).
				WithThumbnail(cards.IconURI(w.d.Config.App.BaseURI, card.CardType)).
				WithColor(w.d.Config.App.BotColor),
		),
	)

	return nil
}
