// Package admin is the /admin command: bot administrators grant liens, gold
// stars, boxes and player experience. Every action is logged.
package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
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
								{Name: "Limited", Value: string(models.LootBoxLimited)},
							},
						},
						discord.ApplicationCommandOptionString{
							Name:         "card",
							Description:  "The card the box yields (special and limited boxes)",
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
			},
		},
		Register: func(r handler.Router) {
			r.Command("/admin/give-liens", cmd.GiveLiens)
			r.Command("/admin/give-gold-stars", cmd.GiveGoldStars)
			r.Command("/admin/give-box", cmd.GiveBox)
			r.Command("/admin/give-xp", cmd.GiveXP)

			r.Autocomplete("/admin/give-box/card", cmd.autocompleteCard)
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

// ephemeral is a short ephemeral message.
func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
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
		return event.CreateMessage(ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	if err := cmd.deps.DB.UpdatePlayer(event.Ctx, player.ID,
		ant.Inc(&models.Players.Liens, amount),
	); err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_liens", "amount", amount)

	return event.CreateMessage(ephemeral(fmt.Sprintf("Added %d liens to %s.", amount, player.Username)))
}

// GiveGoldStars handles /admin give-gold-stars.
func (cmd *adminCommand) GiveGoldStars(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	if err := cmd.deps.DB.UpdatePlayer(event.Ctx, player.ID,
		ant.Inc(&models.Players.GoldStars, amount),
	); err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_gold_stars", "amount", amount)

	return event.CreateMessage(ephemeral(fmt.Sprintf("Added %d gold stars to %s.", amount, player.Username)))
}

// GiveBox handles /admin give-box.
func (cmd *adminCommand) GiveBox(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ephemeral(err.Error()))
		}
		return err
	}

	boxType := models.LootBoxType(event.SlashCommandInteractionData().String("type"))
	amount, _ := event.SlashCommandInteractionData().OptInt("amount")
	if amount == 0 {
		amount = 1
	}
	cardTypeID, _ := event.SlashCommandInteractionData().OptString("card")

	if !boxTypeValid(boxType) {
		return event.CreateMessage(ephemeral("Unknown box type."))
	}

	switch cardModeFor(boxType) {
	case cardNone:
		if cardTypeID != "" {
			return event.CreateMessage(ephemeral("This box type cannot be tied to a card."))
		}
	case cardRequired:
		if cardTypeID == "" {
			return event.CreateMessage(ephemeral("This box type needs a card."))
		}
	}
	if cardTypeID != "" {
		if _, ok := cards.Cards[cardTypeID]; !ok {
			return event.CreateMessage(ephemeral("Unknown card."))
		}
	}

	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		if boxType == models.LootBoxLimited {
			for range amount {
				if err := lootbox.GrantLimited(event.Ctx, tx, player.ID, cardTypeID); err != nil {
					return err
				}
			}
			return nil
		}

		boxes := make([]*models.LootBox, amount)
		for i := range boxes {
			boxes[i] = &models.LootBox{PlayerID: player.ID, Type: boxType}
			if cardTypeID != "" {
				cardID := cardTypeID
				boxes[i].CardTypeID = &cardID
			}
		}

		return tx.LootBoxes.Insert(event.Ctx, boxes...)
	})
	if err != nil {
		return err
	}

	logAction(adminID, player.ID, "give_box", "type", boxType, "amount", amount, "card", cardTypeID)

	return event.CreateMessage(ephemeral(fmt.Sprintf("Added %d %s box(es) to %s.", amount, boxType, player.Username)))
}

// GiveXP handles /admin give-xp.
func (cmd *adminCommand) GiveXP(event *handler.CommandEvent) error {
	adminID := event.User().ID.String()
	if !cmd.deps.Config.IsAdmin(adminID) {
		return event.CreateMessage(ephemeral("You are not allowed to use this command."))
	}

	player, err := cmd.loadTarget(event)
	if err != nil {
		if errors.As(err, new(errNotBegun)) {
			return event.CreateMessage(ephemeral(err.Error()))
		}
		return err
	}

	amount := int64(event.SlashCommandInteractionData().Int("amount"))

	levelBefore := player.Level
	levelUp := player.GiveXP(amount)

	if err := cmd.deps.DB.UpdatePlayer(event.Ctx, player.ID,
		ant.Set(&models.Players.ExperiencePoints, player.ExperiencePoints),
		ant.Set(&models.Players.ExperiencePointsThreshold, player.ExperiencePointsThreshold),
		ant.Set(&models.Players.Level, player.Level),
	); err != nil {
		return err
	}

	if levelUp {
		notifications.DispatchPlayerLevelUp(cmd.deps, player, levelBefore)
	}

	logAction(adminID, player.ID, "give_xp", "amount", amount)

	return event.CreateMessage(ephemeral(fmt.Sprintf("Added %d XP to %s (level %d).", amount, player.Username, player.Level)))
}

// autocompleteCard suggests card type ids for /admin give-box's card option.
func (cmd *adminCommand) autocompleteCard(event *handler.AutocompleteEvent) error {
	if err := event.AutocompleteResult(cardTypeChoices(event.Data.String("card"))); err != nil {
		slog.Error("could not answer autocomplete", "err", err)
		return nil
	}

	return nil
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
