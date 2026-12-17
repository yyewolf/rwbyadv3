package preprod

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "preprod"
	commandDescription = "All commands available to the preprod environmet"
)

type preprodCommand struct {
	deps *deps.Deps
}

func PreprodCommand(deps *deps.Deps) builder.Command {
	var cmd preprodCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Preprod",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
			// subcommands for bugs and issues
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "lootbox",
					Description: "Report a bug",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "player_xp",
					Description: "Give yourself xp",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "amount",
							Description: "How much XP do you need ?",
							MinValue:    new(0),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "player_level",
					Description: "Set your player level",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "level",
							Description: "What level do you want",
							MinValue:    new(0),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "liens",
					Description: "Set your amount of liens",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "liens",
							Description: "What amount of liens do you want",
							MinValue:    new(0),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "backpacks",
					Description: "Set your amount of backpacks",
					Options: []discord.ApplicationCommandOption{
						discord.ApplicationCommandOptionInt{
							Name:        "backpacks",
							Description: "What amount of backpacks do you want",
							MinValue:    new(1),
							Required:    true,
						},
					},
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "arena",
					Description: "Spawn an arena in this channel",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/preprod/lootbox", cmd.DoLootBox)
			r.Command("/preprod/player_xp", cmd.GivePlayerXP)
			r.Command("/preprod/player_level", cmd.SetPlayerLevel)
			r.Command("/preprod/liens", cmd.SetLiens)
			r.Command("/preprod/backpacks", cmd.SetBackpack)
			r.Command("/preprod/arena", cmd.DoArena)
		},
	}
}

// Commands returns the preprod commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		PreprodCommand(deps),
	}
}

func (cmd *preprodCommand) DoLootBox(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes)
	if err != nil {
		return err
	}

	// The grants and their box.given records go in one transaction.
	err = cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		for _, t := range models.LootBoxTypes() {
			if err := tx.LootBoxes.Insert(event.Ctx, &models.LootBox{PlayerID: currentPlayer.ID, Type: t}); err != nil {
				return err
			}
			if err := ledger.Record(event.Ctx, tx, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourcePreprod,
				PlayerID: currentPlayer.ID,
				Data:     map[string]any{"box": string(t)},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	count, err := cmd.deps.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, currentPlayer.ID)).Count(event.Ctx)
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("You now have %d loot boxes", count),
	)
}

func (cmd *preprodCommand) GivePlayerXP(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	amount := event.SlashCommandInteractionData().Int("amount")
	levelUp := currentPlayer.GiveXP(int64(amount))

	err = cmd.deps.DB.UpdatePlayer(event.Ctx, currentPlayer.ID,
		ant.Set(&models.Players.ExperiencePoints, currentPlayer.ExperiencePoints),
		ant.Set(&models.Players.ExperiencePointsThreshold, currentPlayer.ExperiencePointsThreshold),
		ant.Set(&models.Players.Level, currentPlayer.Level),
	)
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done, level up : %v", levelUp),
	)
}

func (cmd *preprodCommand) SetPlayerLevel(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	level := event.SlashCommandInteractionData().Int("level")
	currentPlayer.Level = int64(level)
	currentPlayer.ExperiencePoints = 0
	currentPlayer.ExperiencePointsThreshold = currentPlayer.GetNextLevelXP()

	err = cmd.deps.DB.UpdatePlayer(event.Ctx, currentPlayer.ID,
		ant.Set(&models.Players.ExperiencePoints, currentPlayer.ExperiencePoints),
		ant.Set(&models.Players.ExperiencePointsThreshold, currentPlayer.ExperiencePointsThreshold),
		ant.Set(&models.Players.Level, currentPlayer.Level),
	)
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done."),
	)
}

func (cmd *preprodCommand) SetLiens(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	// The set records its difference as one liens.change event of Source
	// preprod, so the supply rule survives an arbitrary overwrite. Both
	// statements go in one transaction.
	if err := cmd.deps.DB.Tx(event.Ctx, func(tx *models.DB) error {
		return ledger.SetLiens(event.Ctx, tx, currentPlayer.ID,
			int64(event.SlashCommandInteractionData().Int("liens")),
			ledger.SourcePreprod,
		)
	}); err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done."),
	)
}

func (cmd *preprodCommand) SetBackpack(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	backpacks := event.SlashCommandInteractionData().Int("backpacks")
	err = cmd.deps.DB.UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.BackpackLevel, int64(backpacks)))
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done."),
	)
}

// DoArena spawns an arena in the current channel, ignoring the cooldown.
func (cmd *preprodCommand) DoArena(event *handler.CommandEvent) error {
	guildID := event.GuildID()
	if guildID == nil {
		return event.CreateMessage(ui.Ephemeral("This command only works in a server."))
	}

	if _, err := arenas.SpawnForced(event.Ctx, cmd.deps, guildID.String(), event.Channel().ID().String()); err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral("Arena spawned."))
}
