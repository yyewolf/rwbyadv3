package topgg

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

type botVote struct {
	_         struct{} `additionalProperties:"true"`
	Bot       string   `json:"bot"`
	User      string   `json:"user"`
	Type      string   `json:"type"`
	IsWeekend bool     `json:"isWeekend" required:"false"`
	Query     string   `json:"query" required:"false"`
}

type voteInput struct {
	Authorization string `header:"Authorization"`
	Body          botVote
}

type voteOutput struct {
	Body string
}

func HandleTopGg(deps *deps.Deps) func(context.Context, *voteInput) (*voteOutput, error) {
	ok := &voteOutput{Body: "ok"}

	return func(_ context.Context, in *voteInput) (*voteOutput, error) {
		if in.Authorization != deps.Config.TopGg.Token {
			slog.Error("Wrong token received for vote.", "from", "topgg")
			return nil, huma.Error403Forbidden("Forbidden")
		}

		req := in.Body

		userID, err := snowflake.Parse(req.User)
		if err != nil {
			slog.Error("Can't parse user id.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error403Forbidden("Forbidden")
		}

		ctx := context.Background()

		player, err := deps.DB.LoadPlayer(ctx, userID)
		if err != nil {
			slog.Error("Can't get user from ctx.", "from", "topgg", "req", req, "err", err)
			return ok, nil
		}

		daily, err := deps.DB.GetOrCreateDaily(ctx, player.ID)
		if err != nil {
			slog.Error("Can't get the player's daily reward state.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}

		// Check if we increment or reset streak
		if time.Since(daily.LastVoteAt) > 24*time.Hour {
			daily.Streak = 0
		}
		daily.Streak++

		_, err = deps.DB.Dailies.Where(ant.Eq(&models.Dailies.ID, daily.ID)).Update(ctx,
			ant.Set(&models.Dailies.HasVoted, true),
			ant.Set(&models.Dailies.LastVoteAt, time.Now()),
			ant.Set(&models.Dailies.Streak, daily.Streak),
		)

		if err != nil {
			slog.Error("Can't store vote into database.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}

		slog.Info("Got vote from player.", "from", "topgg", "player", req.User)

		notifications.DispatchDm(deps, player, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Daily Reward :").
					WithColor(deps.Config.App.BotColor).
					WithDescription(
						utils.Joinln(
							"Thank you for your vote !",
							fmt.Sprintf("You can claim your reward with %s !", deps.CommandMention("daily")),
						),
					).
					WithEmbedFooter(deps.Footer()),
			),
		)

		return ok, nil
	}
}
