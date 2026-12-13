package settings

import (
	"context"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "settings"
	commandDescription = "Choose which direct messages you receive"

	componentId    = "/settings/{player_id}/{setting}"
	componentIdFmt = "/settings/%s/%s"
)

// settingToggle is one notification a player can turn on or off.
type settingToggle struct {
	key   string
	label string
	get   func(*models.PlayerSetting) bool
	set   func(*models.PlayerSetting, bool)
}

// toggles are the settings a player can flip, in display order.
var toggles = []settingToggle{
	{
		key:   "level_up",
		label: "Level up DMs",
		get:   func(s *models.PlayerSetting) bool { return s.NotifyLevelUp },
		set:   func(s *models.PlayerSetting, on bool) { s.NotifyLevelUp = on },
	},
	{
		key:   "card_level_up",
		label: "Card level up DMs",
		get:   func(s *models.PlayerSetting) bool { return s.NotifyCardLevelUp },
		set:   func(s *models.PlayerSetting, on bool) { s.NotifyCardLevelUp = on },
	},
	{
		key:   "market",
		label: "Market DMs",
		get:   func(s *models.PlayerSetting) bool { return s.NotifyMarket },
		set:   func(s *models.PlayerSetting, on bool) { s.NotifyMarket = on },
	},
	{
		key:   "trades",
		label: "Trade DMs",
		get:   func(s *models.PlayerSetting) bool { return s.NotifyTrades },
		set:   func(s *models.PlayerSetting, on bool) { s.NotifyTrades = on },
	},
	{
		key:   "missions",
		label: "Mission DMs",
		get:   func(s *models.PlayerSetting) bool { return s.NotifyMissions },
		set:   func(s *models.PlayerSetting, on bool) { s.NotifyMissions = on },
	},
}

func toggleByKey(key string) (settingToggle, bool) {
	for _, t := range toggles {
		if t.key == key {
			return t, true
		}
	}

	return settingToggle{}, false
}

type settingsCommand struct {
	deps *deps.Deps
}

func SettingsCommand(deps *deps.Deps) builder.Command {
	var cmd settingsCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *settingsCommand) HandleCommand(event *handler.CommandEvent) error {
	_, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	settings, err := cmd.settingsFor(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}

	return event.Respond(
		discord.InteractionResponseTypeCreateMessage,
		discord.NewMessageCreate().
			WithEmbeds(cmd.generator(settings)).
			WithComponents(cmd.components(settings)),
	)
}

func (cmd *settingsCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters
	playerID := event.Vars["player_id"]
	setting := event.Vars["setting"]

	event.DeferUpdateMessage()
	if playerID != event.User().ID.String() {
		return nil
	}

	toggle, ok := toggleByKey(setting)
	if !ok {
		return nil
	}

	settings, err := cmd.toggle(event.Ctx, playerID, toggle)
	if err != nil {
		return err
	}

	_, err = event.UpdateInteractionResponse(
		discord.NewMessageUpdate().
			AddEmbeds(cmd.generator(settings)).
			AddComponents(cmd.components(settings)),
	)
	return err
}

// settingsFor loads a player's settings, or the defaults when they have no
// row yet.
func (cmd *settingsCommand) settingsFor(ctx context.Context, playerID string) (*models.PlayerSetting, error) {
	settings, err := cmd.deps.DB.PlayerSettings.
		Where(ant.Eq(&models.PlayerSettings.PlayerID, playerID)).
		First(ctx)
	if err != nil {
		if !models.IsNotFound(err) {
			return nil, err
		}
		return models.DefaultPlayerSettings(playerID), nil
	}

	return settings, nil
}

func (cmd *settingsCommand) toggle(ctx context.Context, playerID string, toggle settingToggle) (*models.PlayerSetting, error) {
	settings, err := cmd.settingsFor(ctx, playerID)
	if err != nil {
		return nil, err
	}

	toggle.set(settings, !toggle.get(settings))

	err = cmd.deps.DB.Tx(ctx, func(tx *models.DB) error {
		_, err := tx.PlayerSettings.Upsert(ctx, settings, ant.OnConflict(&models.PlayerSettings.PlayerID))
		return err
	})
	if err != nil {
		return nil, err
	}

	return settings, nil
}
