package notifications

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Deps is what the notification workers read: the settings and cards from
// the database, the embed color and card art from the config, the job
// client the level up workers queue their DM on, and Discord to open the
// DM channels and send.
type Deps struct {
	// Rand rolls the level up rewards; RegisterWorkers refuses a nil one.
	Rand    lootkit.Source
	DB      *models.DB
	Config  *env.Config
	Jobs    *jobs.Client
	Discord Messenger
}

// Messenger opens a player's DM channel and posts in it. The bot's REST
// client is one.
type Messenger interface {
	CreateDMChannel(userID snowflake.ID, opts ...rest.RequestOpt) (*discord.DMChannel, error)
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// RegisterWorkers adds the notification workers to the job client. Call once,
// before the client starts.
func RegisterWorkers(workers *river.Workers, d Deps) {
	if d.Rand == nil {
		panic("notifications: RegisterWorkers without a random source")
	}
	river.AddWorker(workers, &sendDmWorker{d: d})        // Some component needs to send a DM
	river.AddWorker(workers, &cardLevelUpWorker{d: d})   // A card just leveled up
	river.AddWorker(workers, &playerLevelUpWorker{d: d}) // A player just leveled up
}
