package preprod

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	commandName        = "preprod"
	commandDescription = "All commands available to the preprod environmet"
)

type preprodCommand struct {
	app interfaces.App
}

func PreprodCommand(app interfaces.App) builder.Command {
	var cmd preprodCommand

	cmd.app = app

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
							MinValue:    utils.Optional(0),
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
							MinValue:    utils.Optional(0),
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
							MinValue:    utils.Optional(0),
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
							MinValue:    utils.Optional(1),
							Required:    true,
						},
					},
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/preprod/lootbox", cmd.DoLootBox)
			r.Command("/preprod/player_xp", cmd.GivePlayerXP)
			r.Command("/preprod/player_level", cmd.SetPlayerLevel)
			r.Command("/preprod/liens", cmd.SetLiens)
			r.Command("/preprod/backpacks", cmd.SetLiens)
		},
	}
}

// Commands returns the preprod commands.
func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		PreprodCommand(app),
	}
}

func (cmd *preprodCommand) DoLootBox(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes)
	if err != nil {
		return err
	}

	for _, t := range models.LootBoxTypes() {
		err := cmd.app.Db().LootBoxes.Insert(event.Ctx, &models.LootBox{PlayerID: currentPlayer.ID, Type: t})
		if err != nil {
			return err
		}
	}

	count, err := cmd.app.Db().LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, currentPlayer.ID)).Count(event.Ctx)
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("You now have %d loot boxes", count),
	)
}

func (cmd *preprodCommand) GivePlayerXP(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	amount := event.SlashCommandInteractionData().Int("amount")
	levelUp := currentPlayer.GiveXP(int64(amount))

	err = cmd.app.Db().UpdatePlayer(event.Ctx, currentPlayer.ID,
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
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	level := event.SlashCommandInteractionData().Int("level")
	currentPlayer.Level = int64(level)
	currentPlayer.ExperiencePoints = 0
	currentPlayer.ExperiencePointsThreshold = currentPlayer.GetNextLevelXP()

	err = cmd.app.Db().UpdatePlayer(event.Ctx, currentPlayer.ID,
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
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	err = cmd.app.Db().UpdatePlayer(event.Ctx, currentPlayer.ID,
		ant.Set(&models.Players.Liens, int64(event.SlashCommandInteractionData().Int("liens"))),
	)
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done."),
	)
}

func (cmd *preprodCommand) SetBackpack(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.app.Db().LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	backpacks := event.SlashCommandInteractionData().Int("backpacks")
	err = cmd.app.Db().UpdatePlayer(event.Ctx, currentPlayer.ID, ant.Set(&models.Players.BackpackLevel, int64(backpacks)))
	if err != nil {
		return err
	}

	return event.CreateMessage(
		discord.NewMessageCreate().
			WithContentf("Ok done."),
	)
}
