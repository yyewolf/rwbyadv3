// Package admin is the /admin command: bot administrators grant liens, gold
// stars, boxes and player experience. Every action is logged.
package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

const (
	commandName        = "admin"
	commandDescription = "Bot administrator commands"
)

type adminCommand struct {
	deps *deps.Deps
}

// AdminCommand builds the /admin command. It stays global, but Discord hides
// it from members without the Administrator permission, and the handlers
// refuse non-admins anyway.
func AdminCommand(deps *deps.Deps) builder.Command {
	var cmd adminCommand

	cmd.deps = deps

	administrator := discord.PermissionAdministrator

	return builder.Command{
		Menu: "Admin",
		Create: discord.SlashCommandCreate{
			Name:                     commandName,
			Description:              commandDescription,
			DefaultMemberPermissions: omit.New(&administrator),
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "give-liens",
					Description: "Give liens to a player",
					Options: []discord.ApplicationCommandOption{
						userOption(),
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How many liens to give",
							MinValue:    new(1),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "give-gold-stars",
					Description: "Give gold stars to a player",
					Options: []discord.ApplicationCommandOption{
						userOption(),
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How many gold stars to give",
							MinValue:    new(1),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "give-box",
					Description: "Give loot boxes to a player",
					Options: []discord.ApplicationCommandOption{
						userOption(),
						discord.ApplicationCommandOptionString{
							Name:        "type",
							Description: "Which box type",
							Required:    true,
							Choices: []discord.ApplicationCommandOptionChoiceString{
								{Name: "Classic", Value: string(models.LootBoxClassic)},
								{Name: "Rare", Value: string(models.LootBoxRare)},
								{Name: "Special", Value: string(models.LootBoxSpecial)},
							},
						},
						discord.ApplicationCommandOptionString{
							Name:         "card",
							Description:  "The card the box yields (special boxes)",
							Required:     false,
							Autocomplete: true,
						},
						discord.ApplicationCommandOptionString{
							Name:         "set",
							Description:  "The set the box rolls from (special boxes)",
							Required:     false,
							Autocomplete: true,
						},
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How many boxes to give",
							MinValue:    new(1),
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "give-xp",
					Description: "Give experience points to a player",
					Options: []discord.ApplicationCommandOption{
						userOption(),
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How much XP to give",
							MinValue:    new(1),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "give-badge",
					Description: "Give a granted badge to a player",
					Options: []discord.ApplicationCommandOption{
						userOption(),
						discord.ApplicationCommandOptionString{
							Name:        "badge",
							Description: "Which badge to give",
							Required:    true,
							Choices:     badgeChoices(),
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/admin/give-liens", cmd.GiveLiens)
			r.Command("/admin/give-gold-stars", cmd.GiveGoldStars)
			r.Command("/admin/give-box", cmd.GiveBox)
			r.Command("/admin/give-xp", cmd.GiveXP)
			r.Command("/admin/give-badge", cmd.GiveBadge)

			r.Autocomplete("/admin/give-box/card", cmd.autocompleteCard)
			r.Autocomplete("/admin/give-box/set", cmd.autocompleteSet)
		},
	}
}

// Commands returns the admin commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		AdminCommand(deps),
	}
}

func userOption() discord.ApplicationCommandOptionUser {
	return discord.ApplicationCommandOptionUser{
		Name:        "user",
		Description: "Who receives the reward",
		Required:    true,
	}
}

// mention is a player mention.
func mention(userID snowflake.ID) string { return "<@" + userID.String() + ">" }

// logAction records one admin action.
func logAction(adminID, targetID, what string, details ...any) {
	slog.Info("admin action",
		append([]any{"admin_id", adminID, "target", targetID, "action", what}, details...)...)
}

// loadTarget loads the player a reward goes to, replying when they have not
// begun the game yet. It returns nil when it replied.
func (cmd *adminCommand) loadTarget(event *handler.CommandEvent) (*models.Player, error) {
	target := event.SlashCommandInteractionData().User("user")

	player, err := cmd.deps.DB.LoadPlayer(event.Ctx, target.ID)
	if err != nil {
		if errors.Is(err, models.ErrNoPlayer) {
			return nil, errNotBegun(target.ID)
		}
		return nil, err
	}

	return player, nil
}

// errNotBegun says the reward's receiver has not run /begin yet.
type errNotBegun snowflake.ID

func (e errNotBegun) Error() string {
	return mention(snowflake.ID(e)) + " has not started their adventure yet."
}

// GiveLiens handles /admin give-liens.
func (cmd *adminCommand) GiveLiens(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ui.Ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	// The grant and its record go in one transaction: without it a failure
	// between the two statements would move a balance no event describes.
	if err := cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if err := ledger.Liens(event.Ctx, tx, player.ID, amount, ledger.SourceAdmin, ledger.WithOther(adminID)); err != nil {
			return err
		}
		// The kind carries a zero delta: the money is the liens.change row
		// above, and this row only says an admin did it.
		return ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:          ledger.KindAdminGiveLiens,
			Source:        ledger.SourceAdmin,
			PlayerID:      player.ID,
			OtherPlayerID: adminID,
			Data:          map[string]any{"amount": amount},
		})
	}); err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_liens", "amount", amount)

	return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Added %d liens to %s.", amount, player.Username)))
}

// GiveGoldStars handles /admin give-gold-stars.
func (cmd *adminCommand) GiveGoldStars(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ui.Ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	if err := cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if err := ledger.Dust(event.Ctx, tx, player.ID, amount, ledger.SourceAdmin, ledger.WithOther(adminID)); err != nil {
			return err
		}
		// The kind carries a zero delta: the money is the dust.change row
		// above, and this row only says an admin did it.
		return ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:          ledger.KindAdminGiveDust,
			Source:        ledger.SourceAdmin,
			PlayerID:      player.ID,
			OtherPlayerID: adminID,
			Data:          map[string]any{"amount": amount},
		})
	}); err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_gold_stars", "amount", amount)

	return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Added %d gold stars to %s.", amount, player.Username)))
}

// GiveBox handles /admin give-box.
func (cmd *adminCommand) GiveBox(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ui.Ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	boxType := models.LootBoxType(event.SlashCommandInteractionData().String("type"))
	amount, _ := event.SlashCommandInteractionData().OptInt("amount")
	if amount == 0 {
		amount = 1
	}
	cardTypeID, _ := event.SlashCommandInteractionData().OptString("card")
	setID, _ := event.SlashCommandInteractionData().OptString("set")

	if !boxTypeValid(boxType) {
		return event.CreateMessage(ui.Ephemeral("Unknown box type."))
	}

	if cardTypeID != "" && setID != "" {
		return event.CreateMessage(ui.Ephemeral("Pick a card or a set, not both."))
	}

	switch cardModeFor(boxType) {
	case cardNone:
		if cardTypeID != "" {
			return event.CreateMessage(ui.Ephemeral("This box type cannot be tied to a card."))
		}
		if setID != "" {
			return event.CreateMessage(ui.Ephemeral("This box type cannot be tied to a set."))
		}
	}
	if cardTypeID != "" {
		if _, ok := cards.Cards[cardTypeID]; !ok {
			return event.CreateMessage(ui.Ephemeral("Unknown card."))
		}
	}

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		// The action itself is recorded once, with a zero delta: the boxes
		// below are the row's own box.given events.
		give := map[string]any{
			"box":    string(boxType),
			"amount": amount,
		}
		if cardTypeID != "" {
			give["card"] = cardTypeID
		}
		if setID != "" {
			give["set"] = setID
		}
		if err := ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:          ledger.KindAdminGiveBox,
			Source:        ledger.SourceAdmin,
			PlayerID:      player.ID,
			OtherPlayerID: adminID,
			Data:          give,
		}); err != nil {
			return err
		}

		if boxType == models.LootBoxSpecial {
			for range amount {
				// GrantSpecial records the box.given itself.
				if err := lootbox.GrantSpecial(event.Ctx, tx, ledger.SourceAdmin, player.ID, cardTypeID, setID, cards.Cards); err != nil {
					return err
				}
			}
			return nil
		}

		boxes := make([]*models.LootBox, amount)
		for i := range boxes {
			boxes[i] = &models.LootBox{PlayerID: player.ID, Type: boxType}
		}
		if err := tx.LootBoxes.Insert(event.Ctx, boxes...); err != nil {
			return err
		}
		boxEvents := make([]ledger.Event, 0, len(boxes))
		for _, b := range boxes {
			boxEvents = append(boxEvents, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourceAdmin,
				PlayerID: player.ID,
				Data:     map[string]any{"box": string(b.Type)},
			})
		}
		return ledger.Record(event.Ctx, tx, boxEvents...)
	})
	if errors.Is(err, lootbox.ErrSetTooSmall) {
		return event.CreateMessage(ui.Ephemeral(err.Error()))
	}
	if err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_box", "type", boxType, "amount", amount, "card", cardTypeID, "set", setID)

	return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Added %d %s box(es) to %s.", amount, boxType, player.Username)))
}

// GiveXP handles /admin give-xp.
func (cmd *adminCommand) GiveXP(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ui.Ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	levelBefore := player.Level
	levelUp := player.GiveXP(amount)

	if err := cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if err := tx.UpdatePlayer(event.Ctx, player.ID,
			ant.Set(&models.Players.ExperiencePoints, player.ExperiencePoints),
			ant.Set(&models.Players.ExperiencePointsThreshold, player.ExperiencePointsThreshold),
			ant.Set(&models.Players.Level, player.Level),
		); err != nil {
			return err
		}
		return ledger.Record(event.Ctx, tx, ledger.Event{
			Kind:          ledger.KindAdminOther,
			Source:        ledger.SourceAdmin,
			PlayerID:      player.ID,
			OtherPlayerID: adminID,
			Data:          map[string]any{"what": "give_xp", "amount": amount},
		})
	}); err != nil {
		return err
	}

	if levelUp {
		notifications.DispatchPlayerLevelUp(cmd.deps, player, levelBefore)
	}

	logAction(adminID, player.ID, "give_xp", "amount", amount)

	return event.CreateMessage(ui.Ephemeral(fmt.Sprintf("Added %d XP to %s (level %d).", amount, player.Username, player.Level)))
}

// GiveBadge handles /admin give-badge: it grants a granted-kind badge to a
// player.
func (cmd *adminCommand) GiveBadge(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ui.Ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	badgeID := event.SlashCommandInteractionData().String("badge")

	reply, err := cmd.giveBadge(event.Ctx, adminID, player, badgeID, time.Now())
	if err != nil {
		var refused errRefused
		if errors.As(err, &refused) {
			return event.CreateMessage(ui.Ephemeral(err.Error()))
		}
		return err
	}

	return event.CreateMessage(ui.Ephemeral(reply))
}

// errRefused is a user-facing refusal of a grant: nothing was written and
// the message says why.
type errRefused string

func (e errRefused) Error() string { return string(e) }

// giveBadge awards a granted badge to a player and returns the reply
// message. Earned badges are refused: they come from play, not from a
// command. A refused grant writes nothing.
func (cmd *adminCommand) giveBadge(ctx context.Context, adminID string, player *models.Player, badgeID string, now time.Time) (string, error) {
	badge, ok := badges.Get(badgeID)
	if !ok {
		return "", errRefused("Unknown badge.")
	}
	if badge.Kind != badges.KindGranted {
		return "", errRefused(fmt.Sprintf("The %s **%s** badge is earned by playing: it cannot be given.", badge.Emoji, badge.Name))
	}

	// The badge and its admin row go in one transaction: the grant is
	// recorded with the action that caused it.
	if err := cmd.deps.DB.Tx(ctx, func(tx *models.DB) error {
		if _, err := badges.Award(ctx, tx, ledger.SourceAdmin, player.ID, badgeID, now); err != nil {
			return err
		}
		return ledger.Record(ctx, tx, ledger.Event{
			Kind:          ledger.KindAdminOther,
			Source:        ledger.SourceAdmin,
			PlayerID:      player.ID,
			OtherPlayerID: adminID,
			Data:          map[string]any{"what": "give_badge", "badge": badgeID},
		})
	}); err != nil {
		return "", err
	}

	logAction(adminID, player.ID, "give_badge", "badge", badgeID)

	return fmt.Sprintf("Gave the %s **%s** badge to %s.", badge.Emoji, badge.Name, player.Username), nil
}

// badgeChoices lists the badges the badge option offers: the granted badges
// only, since earned badges come from play.
func badgeChoices() []discord.ApplicationCommandOptionChoiceString {
	choices := make([]discord.ApplicationCommandOptionChoiceString, 0, 2)
	for _, badge := range badges.All() {
		if badge.Kind != badges.KindGranted {
			continue
		}
		choices = append(choices, discord.ApplicationCommandOptionChoiceString{
			Name:  fmt.Sprintf("%s %s", badge.Emoji, badge.Name),
			Value: badge.ID,
		})
	}

	return choices
}

// autocompleteCard suggests card type ids for /admin give-box's card option.
func (cmd *adminCommand) autocompleteCard(event *handler.AutocompleteEvent) error {
	if err := event.AutocompleteResult(cardTypeChoices(event.Data.String("card"))); err != nil {
		slog.Error("could not answer autocomplete", "err", err)
		return nil
	}

	return nil
}

// autocompleteSet suggests set names for /admin give-box's set option.
func (cmd *adminCommand) autocompleteSet(event *handler.AutocompleteEvent) error {
	if err := event.AutocompleteResult(setChoices(event.Data.String("set"))); err != nil {
		slog.Error("could not answer autocomplete", "err", err)
		return nil
	}

	return nil
}

// setChoices lists up to 25 set names matching the query, sorted, only
// sets a set box may roll from: at least two families.
func setChoices(query string) []discord.AutocompleteChoice {
	query = strings.ToLower(strings.TrimSpace(query))

	sets := lootbox.Sets(cards.Cards)
	names := make([]string, 0, len(sets))
	for name, families := range sets {
		if families < 2 {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	choices := make([]discord.AutocompleteChoice, 0, 25)
	for _, name := range names {
		if query != "" && !strings.Contains(strings.ToLower(name), query) {
			continue
		}

		choices = append(choices, discord.AutocompleteChoiceString{
			Name:  name,
			Value: name,
		})
		if len(choices) == 25 {
			break
		}
	}

	return choices
}

// cardTypeChoices lists up to 25 card types matching the query, by id or
// name, in id order.
func cardTypeChoices(query string) []discord.AutocompleteChoice {
	query = strings.ToLower(strings.TrimSpace(query))

	ids := make([]string, 0, len(cards.Cards))
	for id := range cards.Cards {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	choices := make([]discord.AutocompleteChoice, 0, 25)
	for _, id := range ids {
		card := cards.Cards[id]
		if query != "" &&
			!strings.Contains(strings.ToLower(id), query) &&
			!strings.Contains(strings.ToLower(card.Name), query) {
			continue
		}

		choices = append(choices, discord.AutocompleteChoiceString{
			Name:  fmt.Sprintf("%s (%s)", card.Name, id),
			Value: id,
		})
		if len(choices) == 25 {
			break
		}
	}

	return choices
}
