// Package missions is the /mission and /hunt commands: send one of your
// available cards away for a while, then see it come back with rewards.
// A hunt is the longer, riskier expedition.
package missions

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandNameMission = "mission"
	commandNameHunt    = "hunt"

	missionDescription = "Send a card on a mission"
	huntDescription    = "Send a card on a hunt, longer but riskier"

	// How long each expedition runs.
	missionDuration = time.Hour
	huntDuration    = 4 * time.Hour
)

// ErrAlreadyRunning says the player already has an expedition of this kind.
var ErrAlreadyRunning = errors.New("expedition already running")

type expeditionCommands struct {
	deps *deps.Deps
}

// Commands returns the /mission and /hunt commands and wires the end worker.
func Commands(deps *deps.Deps) []builder.Command {
	var cmd expeditionCommands
	cmd.deps = deps

	river.AddWorker(deps.Workers, &expeditionEndWorker{cmd: &cmd})

	// A restart may have lost in-flight end jobs: queue them again; unique
	// inserts skip the expeditions that already have one. Without a
	// database (the command validation test) there is nothing to queue.
	if deps.DB != nil {
		cmd.scheduleActiveEnds(context.Background())
	}

	return []builder.Command{
		cmd.command(commandNameMission, missionDescription, models.ExpeditionMission),
		cmd.command(commandNameHunt, huntDescription, models.ExpeditionHunt),
	}
}

func (cmd *expeditionCommands) command(name, description string, kind models.ExpeditionKind) builder.Command {
	return builder.Command{
		Menu: "Missions",
		Create: discord.SlashCommandCreate{
			Name:        name,
			Description: description,
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "start",
					Description: "Starts it with a card of your inventory.",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionString{
							Name:        "card",
							Description: "Which card do you want to send ? A number, or latest.",
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "status",
					Description: "Check your current missions and hunts.",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/"+name+"/start", cmd.start(kind))
			r.Command("/"+name+"/status", cmd.status)
		},
	}
}

// start sends a card away: the card becomes unavailable for the duration and
// an end job is scheduled for when it comes back.
func (cmd *expeditionCommands) start(kind models.ExpeditionKind) handler.CommandHandler {
	return func(event *handler.CommandEvent) error {
		currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
		if err != nil {
			return err
		}

		card, err := cardref.Find(event.Ctx, cmd.deps.DB, currentPlayer.ID, event.SlashCommandInteractionData().String("card"))
		if msg, ok := cardref.Explain(err); ok {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		if err != nil {
			return err
		}

		expedition, flavor, err := Start(event.Ctx, cmd.deps, currentPlayer, card, kind)
		if msg, ok := StartRefusal(err, kind); ok {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		if err != nil {
			return err
		}

		return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Your card left on a **%s** %s, it will be back <t:%d:R>.", flavor.Title, kind, expedition.EndsAt.Unix())))
	}
}

// Durations is how long each kind of expedition runs.
var Durations = map[models.ExpeditionKind]time.Duration{
	models.ExpeditionMission: missionDuration,
	models.ExpeditionHunt:    huntDuration,
}

var (
	// ErrWrongKind refuses a Grimm on a mission or a character on a hunt.
	ErrWrongKind = errors.New("expedition: wrong card kind")
	// ErrSelectedCard refuses the player's selected card: it stays duelable.
	ErrSelectedCard = errors.New("expedition: the selected card cannot leave")
	// ErrCardGone says the card was listed, auctioned or traded away.
	ErrCardGone = errors.New("expedition: the card is not available")
)

// Start sends card away on an expedition of kind: the card becomes
// unavailable for the kind's duration and an end job is scheduled for when
// it comes back. StartRefusal words the errors a player can cause.
func Start(ctx context.Context, d *deps.Deps, currentPlayer *models.Player, card *models.Card, kind models.ExpeditionKind) (*models.Expedition, Flavor, error) {
	duration := Durations[kind]

	// Hunts send a Grimm, missions a character: refuse the wrong kind
	// before anything else.
	if !CardAllowed(kind, card.Primitive()) {
		return nil, Flavor{}, ErrWrongKind
	}

	// The selected card stays duelable: refuse it instead of
	// unselecting it.
	if currentPlayer.IsSelected(card.ID) {
		return nil, Flavor{}, ErrSelectedCard
	}

	var expedition *models.Expedition

	// The v2 story the card is living; shown on start and in the DM.
	flavor := PickFlavor(kind, rand.New(rand.NewSource(time.Now().UnixNano())))

	err := d.DB.Tx(ctx, func(tx *models.DB) error {
		// Hold the player's row so two starts cannot both pass the
		// one-expedition-per-kind check.
		if _, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, currentPlayer.ID)).
			ForUpdate().
			Single(ctx); err != nil {
			return err
		}

		_, err := tx.Expeditions.
			Where(
				ant.Eq(&models.Expeditions.PlayerID, currentPlayer.ID),
				ant.Eq(&models.Expeditions.Kind, kind),
				ant.Eq(&models.Expeditions.Status, models.ExpeditionActive),
			).
			First(ctx)
		if err == nil {
			return ErrAlreadyRunning
		}
		if !models.IsNotFound(err) {
			return err
		}

		// Listed, auctioned or traded away since the card was resolved.
		card, err := tx.Cards.
			Where(
				ant.Eq(&models.Cards.ID, card.ID),
				ant.Eq(&models.Cards.PlayerID, currentPlayer.ID),
				ant.Eq(&models.Cards.Available, true),
			).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		expedition = &models.Expedition{
			PlayerID: currentPlayer.ID,
			CardID:   card.ID,
			Kind:     kind,
			Flavor:   flavor.ID,
			EndsAt:   time.Now().Add(duration),
			Status:   models.ExpeditionActive,
		}
		if err := tx.Expeditions.Insert(ctx, expedition); err != nil {
			return err
		}

		// The card is out of the inventory for the duration.
		if err := tx.UpdateCard(ctx, card.ID, ant.Set(&models.Cards.Available, false)); err != nil {
			return err
		}

		// Schedule end
		return scheduleEnd(ctx, d, expedition.ID, expedition.EndsAt)
	})
	if models.IsNotFound(err) {
		err = ErrCardGone
	}
	if err != nil {
		return nil, Flavor{}, err
	}
	return expedition, flavor, nil
}

// StartRefusal is what to tell the player when err refused a Start.
func StartRefusal(err error, kind models.ExpeditionKind) (string, bool) {
	switch {
	case errors.Is(err, ErrWrongKind):
		return WrongKindMessage(kind), true
	case errors.Is(err, ErrSelectedCard):
		return "Your selected card cannot leave, select another one first.", true
	case errors.Is(err, ErrAlreadyRunning):
		return fmt.Sprintf("You already have a %s in progress.", kind), true
	case errors.Is(err, ErrCardGone):
		return "Sorry, you do not have this card available anymore...", true
	}
	return "", false
}

// CardAllowed reports whether def may go on that kind of expedition: hunts
// send a Grimm, missions a character. A card the library does not know, or
// that was written before the type field existed, counts as a character.
func CardAllowed(kind models.ExpeditionKind, def *cards.Card) bool {
	isGrimm := def != nil && def.Type == cards.CardTypeGrimm
	if kind == models.ExpeditionHunt {
		return isGrimm
	}
	return !isGrimm
}

// WrongKindMessage is the refusal a start gets when the card is the wrong
// kind, pointing at the expedition that does take it.
func WrongKindMessage(kind models.ExpeditionKind) string {
	if kind == models.ExpeditionHunt {
		return "Hunts are for Grimm, send a character on /mission."
	}
	return "Missions are for characters, send a Grimm on /hunt."
}

// status shows the active mission and hunt, with when they come back.
func (cmd *expeditionCommands) status(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	expeditions, err := cmd.deps.DB.Expeditions.
		Where(
			ant.Eq(&models.Expeditions.PlayerID, currentPlayer.ID),
			ant.Eq(&models.Expeditions.Status, models.ExpeditionActive),
		).
		IncludeOne(&models.Expeditions.Card, models.WithCardDetails).
		All(event.Ctx)
	if err != nil {
		return err
	}

	if len(expeditions) == 0 {
		return event.CreateMessage(ui.Ephemeral("You have no expedition in progress."))
	}

	lines := make([]string, 0, len(expeditions))
	for _, expedition := range expeditions {
		// The flavour's title when the row has one, else the plain kind.
		label := kindLabel(expedition.Kind)
		if flavor, ok := FlavorByID(expedition.Kind, expedition.Flavor); ok {
			label = flavor.Title
		}
		lines = append(lines, fmt.Sprintf(
			"%s : `%s`, back <t:%d:R>.",
			label,
			expedition.Card.PartialString(),
			expedition.EndsAt.Unix(),
		))
	}

	return event.CreateMessage(ui.Ephemeral(utils.Joinln(lines...)))
}

// kindLabel capitalizes an expedition kind for user-facing text.
func kindLabel(kind models.ExpeditionKind) string {
	s := string(kind)
	return strings.ToUpper(s[:1]) + s[1:]
}
