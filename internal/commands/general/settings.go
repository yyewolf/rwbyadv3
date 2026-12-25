package general

import (
	"context"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
	shared "github.com/yyewolf/rwbyadv3/internal/settings"
)

const (
	settingsName        = "settings"
	settingsDescription = "Choose which direct messages you receive"

	settingsComponentID = "/settings/{player_id}/{setting}"
	componentIdFmt      = "/settings/%s/%s"
)

type settingsCommand struct {
	deps *deps.Deps
}

func SettingsCommand(deps *deps.Deps) builder.Command {
	var cmd settingsCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "General",
		Create: discord.SlashCommandCreate{
			Name:        settingsName,
			Description: settingsDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(settingsComponentID, cmd.HandleInteraction)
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
		embedv2.Apply(discord.NewMessageCreate().
			WithEmbeds(cmd.generator(settings)).
			WithComponents(cmd.components(settings))),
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

	toggle, ok := shared.PlayerToggle(setting)
	if !ok {
		return nil
	}

	settings, err := cmd.toggle(event.Ctx, playerID, toggle)
	if err != nil {
		return err
	}

	_, err = event.UpdateInteractionResponse(
		embedv2.ApplyUpdate(discord.NewMessageUpdate().
			AddEmbeds(cmd.generator(settings)).
			AddComponents(cmd.components(settings))),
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

func (cmd *settingsCommand) toggle(ctx context.Context, playerID string, toggle shared.Toggle[models.PlayerSetting]) (*models.PlayerSetting, error) {
	settings, err := cmd.settingsFor(ctx, playerID)
	if err != nil {
		return nil, err
	}

	toggle.Set(settings, !toggle.Get(settings))

	err = cmd.deps.DB.Tx(ctx, func(tx *models.DB) error {
		_, err := tx.PlayerSettings.Upsert(ctx, settings, ant.OnConflict(&models.PlayerSettings.PlayerID))
		return err
	})
	if err != nil {
		return nil, err
	}

	return settings, nil
}
