package topgg

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// webhookEvent is a top.gg v1 webhook delivery. Only the fields the bot uses
// are read; `webhook.test` carries the same `data.user`.
type webhookEvent struct {
	Type string `json:"type"`
	Data struct {
		User struct {
			// The voter's Discord id.
			PlatformID string `json:"platform_id"`
		} `json:"user"`
	} `json:"data"`
}

type voteInput struct {
	Signature string `header:"x-topgg-signature"`
	// The raw bytes, not a parsed body: the signature covers them exactly.
	RawBody []byte
}

type voteOutput struct {
	Body string
}

func HandleTopGg(deps *deps.Deps) func(context.Context, *voteInput) (*voteOutput, error) {
	ok := &voteOutput{Body: "ok"}

	return func(_ context.Context, in *voteInput) (*voteOutput, error) {
		if err := verifySignature(deps.Config.TopGg.WebhookSecret, in.Signature, in.RawBody, time.Now()); err != nil {
			slog.Error("Rejected a top.gg webhook.", "from", "topgg", "err", err)
			return nil, huma.Error401Unauthorized("Unauthorized")
		}

		var req webhookEvent
		if err := json.Unmarshal(in.RawBody, &req); err != nil {
			return nil, huma.Error400BadRequest("Malformed event")
		}

		switch req.Type {
		case "vote.create":
		case "webhook.test":
			slog.Info("Got a test webhook.", "from", "topgg", "user", req.Data.User.PlatformID)
			return ok, nil
		default:
			// Acknowledged so top.gg does not retry an event the bot does not handle.
			slog.Warn("Ignored a top.gg event.", "from", "topgg", "type", req.Type)
			return ok, nil
		}

		userID, err := snowflake.Parse(req.Data.User.PlatformID)
		if err != nil {
			slog.Error("Can't parse user id.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error400BadRequest("Malformed user id")
		}

		ctx := context.Background()

		player, err := deps.DB.LoadPlayer(ctx, userID)
		if err != nil {
			slog.Error("Can't get user from ctx.", "from", "topgg", "req", req, "err", err)
			return ok, nil
		}

		if player.Suspended(time.Now()) {
			slog.Info("Ignored the vote of a suspended player.", "from", "topgg", "player", player.ID)
			return ok, nil
		}

		daily, err := deps.DB.GetOrCreateDaily(ctx, player.ID)
		if err != nil {
			slog.Error("Can't get the player's daily reward state.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}

		now := time.Now()
		daily.Streak = nextStreak(daily.Streak, daily.LastVoteAt, now)

		counted, err := recordVote(ctx, deps.DB, daily, now)
		if err != nil {
			slog.Error("Can't store vote into database.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}
		if !counted {
			slog.Warn("Ignored a repeated top.gg vote.", "from", "topgg", "player", req.Data.User.PlatformID)
			return ok, nil
		}

		slog.Info("Got vote from player.", "from", "topgg", "player", req.Data.User.PlatformID)

		notifications.DispatchDm(deps.Jobs, player, notifications.DmCategoryDaily, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Daily Reward :").
					WithColor(deps.Config.App.BotColor).
					WithDescription(
						strings.Join([]string{
							"Thank you for your vote !",
							fmt.Sprintf("You can claim your reward with %s !", deps.CommandMention("daily")),
						}, "\n"),
					).
					WithEmbedFooter(deps.Footer()),
			),
		)

		return ok, nil
	}
}

// recordVote arms /daily for a vote and stores its streak. top.gg takes one
// vote per user every 12 hours, so a vote recorded less than minVoteGap ago
// is a retried or replayed delivery: the condition makes it a no-op, and
// it neither re-arms /daily nor bumps the streak. It reports whether the
// vote counted.
func recordVote(ctx context.Context, db *models.DB, daily *models.Daily, now time.Time) (bool, error) {
	n, err := db.Dailies.
		Where(
			ant.Eq(&models.Dailies.ID, daily.ID),
			ant.Lt(&models.Dailies.LastVoteAt, now.Add(-minVoteGap)),
		).
		Update(ctx,
			ant.Set(&models.Dailies.HasVoted, true),
			ant.Set(&models.Dailies.LastVoteAt, now),
			ant.Set(&models.Dailies.Streak, daily.Streak),
		)
	return n > 0, err
}

// minVoteGap is the shortest time between two votes the bot counts. top.gg's
// own cooldown is 12 hours; the margin absorbs clock skew.
const minVoteGap = 11 * time.Hour

// nextStreak is a vote's new streak: one more than the last, or a fresh
// start when the last vote is more than a day old.
func nextStreak(streak int64, lastVote, now time.Time) int64 {
	if now.Sub(lastVote) > 24*time.Hour {
		streak = 0
	}
	return streak + 1
}
