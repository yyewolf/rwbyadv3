package topgg

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/votes"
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

		paid, err := votes.Vote(ctx, deps.DB, deps.Rand, player.ID, time.Now())
		if errors.Is(err, votes.ErrRepeated) {
			slog.Warn("Ignored a repeated top.gg vote.", "from", "topgg", "player", req.Data.User.PlatformID)
			return ok, nil
		}
		if err != nil {
			slog.Error("Can't pay the vote.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}

		slog.Info("Got vote from player.", "from", "topgg", "player", req.Data.User.PlatformID)

		notifications.DispatchDm(deps.Jobs, player, notifications.DmCategoryDaily, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitlef("Daily Reward : (%d 🔥)", paid.Streak).
					WithColor(deps.Config.App.BotColor).
					WithDescription(
						strings.Join(append([]string{"Thank you for your vote!", ""}, votes.RewardLines(paid.VoteReward)...), "\n"),
					).
					WithEmbedFooter(deps.Footer()),
			),
		)

		return ok, nil
	}
}
