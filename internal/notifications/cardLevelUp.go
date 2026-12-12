package notifications

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// CardLevelUpArgs tells a player that their card reached a new level.
type CardLevelUpArgs struct {
	PlayerID string    `json:"player_id"`
	CardID   uuid.UUID `json:"card_id"`
	Level    int64     `json:"level"`
}

func (CardLevelUpArgs) Kind() string { return "notify_card_level_up" }

func DispatchCardLevelUp(deps *deps.Deps, p *models.Player, c *models.Card) {
	_, err := deps.Jobs.Insert(context.Background(), CardLevelUpArgs{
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
	n *NotificationsRepository
}

func (w *cardLevelUpWorker) Work(ctx context.Context, job *river.Job[CardLevelUpArgs]) error {
	// TODO : Add check for DMs, GuildChannels, and if the user wants the notification at all
	card, err := w.n.deps.DB.Cards.Find(ctx, job.Args.CardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}

	primitive := card.Primitive()

	dispatchDm(ctx, w.n.deps, job.Args.PlayerID, discord.NewMessageCreate().
		WithEmbeds(
			discord.NewEmbed().
				WithTitle("Congratulations !").
				WithDescriptionf(
					utils.Joinln(
						"<@%s>, your **%s** has leveled up!",
						"Level : **%d**.",
						"XP : **%d/%d**",
					),
					job.Args.PlayerID, primitive.Name,
					card.Level,
					card.ExperiencePoints, card.ExperiencePointsThreshold,
				).
				WithThumbnail(cards.IconURI(w.n.deps.Config.App.BaseURI, card.CardType)).
				WithColor(w.n.deps.Config.App.BotColor),
		),
	)

	return nil
}
