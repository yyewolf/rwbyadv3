package begin

import (
	"context"
	"strconv"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

const (
	commandName        = "begin"
	commandDescription = "Begin your adventure!"

	componentId         = "begin/{player_id}/{page}/{action}"
	componentActionPrev = "prev"
	componentActionNext = "next"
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
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent("/"+componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *beginCommand) HandleCommand(event *handler.CommandEvent) error {
	_, err := cmd.deps.DB.Players.Find(event.Ctx, event.User().ID.String())
	if err != nil && !models.IsNotFound(err) {
		return err
	} else if err == nil {
		return event.Respond(
			discord.InteractionResponseTypeCreateMessage,
			discord.NewMessageCreate().
				WithContentf("You already have an account!").
				WithEphemeral(true),
		)
	}

	playerID := event.User().ID.String()

	st := newStarter(playerID, event.User().Username)
	player := st.player

	claim, err := createPlayerTx(event.Ctx, cmd.deps.DB, st, cards.Cards, time.Now())
	if err != nil {
		return err
	}

	embed, components := cmd.generator(player, 0)
	if claim != nil {
		embed = embed.AddField("Welcome back", welcomeBack(claim), false)
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		embedv2.Apply(discord.NewMessageCreate().
			AddEmbeds(embed).
			AddComponents(components)),
	)
}

func (cmd *beginCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	action := event.Vars["action"]
	page, _ := strconv.Atoi(event.Vars["page"])

	event.DeferUpdateMessage()
	if playerID != event.User().ID.String() {
		return nil
	}

	switch action {
	case componentActionNext:
		page++
	case componentActionPrev:
		page--
	default:
	}

	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	embed, components := cmd.generator(currentPlayer, page)

	_, err = event.UpdateInteractionResponse(
		embedv2.ApplyUpdate(discord.NewMessageUpdate().
			AddEmbeds(embed).
			AddComponents(components)),
	)
	return err
}

// starter is everything /begin creates for a new player.
type starter struct {
	player *models.Player
	star   *models.GithubStar
	daily  *models.Daily
	limits *models.PlayerLimit
	boxes  []*models.LootBox
}

// newStarter builds a new player's rows: the player, a full set of
// dungeons and one free classic box, so a new player can open a card
// right away.
func newStarter(playerID, username string) starter {
	player := models.NewPlayer(playerID, username)
	player.ExperiencePointsThreshold = player.GetNextLevelXP()
	return starter{
		player: player,
		star:   &models.GithubStar{PlayerID: playerID},
		daily:  &models.Daily{PlayerID: playerID},
		limits: &models.PlayerLimit{PlayerID: playerID, DungeonsLeft: models.MaxDungeons},
		boxes:  []*models.LootBox{{PlayerID: playerID, Type: models.LootBoxClassic}},
	}
}

// createPlayerTx inserts everything /begin creates for a new player, then
// claims any veteran welcome-back pack waiting for their Discord id, in one
// transaction. It returns the claim, nil when the player is not a veteran.
func createPlayerTx(ctx context.Context, db *models.DB, st starter, cs map[string]*cards.Card, now time.Time) (*veterans.Claimed, error) {
	var claim *veterans.Claimed
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := tx.Players.Insert(ctx, st.player); err != nil {
			return err
		}
		// The starting liens are a balance like any other: the row the
		// supply rule needs is recorded in the same transaction, and a
		// non-zero starting dust would get its own. player.joined opens
		// the player's timeline.
		evs := []ledger.Event{{
			Kind:     ledger.KindPlayerJoined,
			Source:   ledger.SourceBegin,
			PlayerID: st.player.ID,
		}, {
			Kind:       ledger.KindLiensChange,
			Source:     ledger.SourceBegin,
			PlayerID:   st.player.ID,
			LiensDelta: st.player.Liens,
		}}
		if st.player.Dust != 0 {
			evs = append(evs, ledger.Event{
				Kind:      ledger.KindDustChange,
				Source:    ledger.SourceBegin,
				PlayerID:  st.player.ID,
				DustDelta: st.player.Dust,
			})
		}
		if err := ledger.Record(ctx, tx, evs...); err != nil {
			return err
		}
		if err := tx.GithubStars.Insert(ctx, st.star); err != nil {
			return err
		}
		if err := tx.Dailies.Insert(ctx, st.daily); err != nil {
			return err
		}
		if err := tx.PlayerLimits.Insert(ctx, st.limits); err != nil {
			return err
		}
		if err := tx.LootBoxes.Insert(ctx, st.boxes...); err != nil {
			return err
		}
		boxEvents := make([]ledger.Event, 0, len(st.boxes))
		for _, b := range st.boxes {
			boxEvents = append(boxEvents, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourceBegin,
				PlayerID: st.player.ID,
				Data:     map[string]any{"box": string(b.Type)},
			})
		}
		if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
			return err
		}

		var err error
		claim, err = veterans.Claim(ctx, tx, st.player.ID, cs, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return claim, nil
}
