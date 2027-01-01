package general

import (
	"errors"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/onboarding"
)

const (
	beginName        = "begin"
	beginDescription = "Begin your adventure!"

	// openButtonID launches the Activity on the boxes screen. Anyone may
	// press it: a player lands on their own boxes, someone without an
	// account on the Activity's welcome screen.
	openButtonID = "/begin/open"
	// playButtonID launches the Activity on Home, for /begin run again.
	playButtonID = activities.PlayButtonID

	// legacyComponentID is the pager of the old three page welcome. Those
	// messages still carry its buttons: a press turns them into the new
	// welcome.
	legacyComponentID = "/begin/{player_id}/{page}/{action}"
)

type beginCommand struct {
	deps *deps.Deps
}

func BeginCommand(deps *deps.Deps) builder.Command {
	var cmd beginCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        beginName,
			Description: beginDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(openButtonID, cmd.launch(models.LaunchBoxes))
			r.ButtonComponent(playButtonID, cmd.launch(models.LaunchHome))
			r.ButtonComponent(legacyComponentID, cmd.HandleLegacyPager)
		},
	}
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	res, err := onboarding.Begin(event.Ctx, cmd.deps.DB, event.User().ID.String(), event.User().Username, onboarding.ViaCommand, cards.Cards, time.Now())
	if errors.Is(err, onboarding.ErrExists) {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithContent("You already have an account. Open the game to keep playing.").
				AddActionRow(discord.NewPrimaryButton("Open the game", playButtonID)).
				WithEphemeral(true),
		)
	}
	if err != nil {
		return err
	}

	embed := cmd.welcome(res.Player)
	if res.Claim != nil {
		embed = embed.AddField("Welcome back", welcomeBack(res.Claim), false)
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		embedv2.Apply(discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(cmd.buttons())),
	)
}

// launch answers a welcome button by launching the Activity on a screen.
func (cmd *beginCommand) launch(kind string) handler.ButtonComponentHandler {
	return func(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
		return activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ComponentInteraction,
			models.ActivityLaunch{Kind: kind})
	}
}

// HandleLegacyPager answers the pager of a welcome sent before the
// rework: the message becomes the new welcome, buttons included. Only the
// player it greeted may turn it.
func (cmd *beginCommand) HandleLegacyPager(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	if event.Vars["player_id"] != event.User().ID.String() {
		return event.DeferUpdateMessage()
	}
	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}
	return event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().
		AddEmbeds(cmd.welcome(player)).
		AddComponents(cmd.buttons())))
}
