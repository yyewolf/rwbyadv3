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
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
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

func HandleTopGg(app interfaces.App) func(context.Context, *voteInput) (*voteOutput, error) {
	ok := &voteOutput{Body: "ok"}

	return func(_ context.Context, in *voteInput) (*voteOutput, error) {
		if in.Authorization != app.Config().TopGg.Token {
			slog.Error("Wrong token received for vote.", "from", "topgg")
			return nil, huma.Error403Forbidden("Forbidden")
		}

		req := in.Body

		userID, err := snowflake.Parse(req.User)
		if err != nil {
			slog.Error("Can't parse user id.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error403Forbidden("Forbidden")
		}

		ctx, err := builder.GetContext(
			context.Background(),
			app,
			userID,
			builder.WithPlayer(),
			builder.WithPlayerDaily(),
		)
		if err != nil {
			slog.Error("Can't get user from ctx.", "from", "topgg", "req", req, "err", err)
			return ok, nil
		}

		player := ctx.Value(builder.NewPlayerKey).(*models.Player)

		// Check if we increment or reset streak
		if time.Since(player.Daily.LastVoteAt) > 24*time.Hour {
			player.Daily.Streak = 0
		}
		player.Daily.Streak++

		_, err = app.Db().Dailies.Where(ant.Eq(&models.Dailies.ID, player.Daily.ID)).Update(ctx,
			ant.Set(&models.Dailies.HasVoted, true),
			ant.Set(&models.Dailies.LastVoteAt, time.Now()),
			ant.Set(&models.Dailies.Streak, player.Daily.Streak),
		)

		if err != nil {
			slog.Error("Can't store vote into database.", "from", "topgg", "req", req, "err", err)
			return nil, huma.Error500InternalServerError("Internal Server Error")
		}

		slog.Info("Got vote from player.", "from", "topgg", "player", req.User)

		notifications.DispatchDm(app, player, discord.NewMessageCreate().
			WithEmbeds(
				discord.NewEmbed().
					WithTitle("Daily Reward :").
					WithColor(app.Config().App.BotColor).
					WithDescription(
						utils.Joinln(
							"Thank you for your vote !",
							fmt.Sprintf("You can claim your reward with %s !", app.CommandMention("daily")),
						),
					).
					WithEmbedFooter(app.Footer()),
			),
		)

		return ok, nil
	}
}
